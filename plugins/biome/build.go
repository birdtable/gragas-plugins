package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const shownName = "shown.json"

// Build writes the config of the run: for each folder that holds a package or that a decision names, an override that
// says every rule of the request, on or off, and one more for each set of files an entry names. A later override wins,
// so a folder below comes after the folders above it. What cannot be carried out is named, and the rule checks more,
// never less.
func (Biome) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	lines, err := projectLines(req.Own)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	keys := map[string]bool{}
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			if err := asked(e.PresetEntry, fmt.Sprintf("/packages/%d/entries/%d", p, i)); err != nil {
				return wire.BuildResponse{}, err
			}
			keys[e.Key] = true
		}
	}
	b := &building{req: req, keys: slices.Sorted(maps.Keys(keys)), missed: []wire.NotDone{}}
	var overrides []override
	byFolder := map[string][]override{}
	for _, folder := range b.folders() {
		more, err := b.folder(folder)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		byFolder[folder] = more
		overrides = append(overrides, more...)
	}
	// The project's own lines come last: each holds its one file, whatever stands before it.
	for _, l := range lines {
		o, err := b.raised(l, byFolder)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		overrides = append(overrides, o)
	}
	run, err := started(lines)
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the run script does not write: %v", err)
	}
	built, err := text(overrides)
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the built config does not write: %v", err)
	}
	out := wire.BuildResponse{
		Files: []wire.BuiltFile{
			{Path: scriptName, Text: run, Role: wire.RoleBuilt},
			{Path: configName, Text: built, Role: wire.RoleBuilt},
		},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: b.missed,
	}
	if len(req.Shown) > 0 {
		shown, err := json.Marshal(struct {
			Shown []wire.RuleChange `json:"shown"`
		}{req.Shown})
		if err != nil {
			return wire.BuildResponse{}, plugin.Bugf("the shown rules did not encode: %v", err)
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: string(shown) + "\n", Role: wire.RoleShown})
	}
	return out, nil
}

// projectLines are the lines of the project's own file, none where it has none.
func projectLines(own []wire.File) ([]ownLine, error) {
	var out []ownLine
	for i, f := range own {
		at := fmt.Sprintf("/own/%d", i)
		if path.Base(f.Path) != ownName || i > 0 {
			return nil, plugin.Refusedf(at, "the plugin takes one file of a project's own lines, %s", ownName)
		}
		lines, err := ownLines(f.Data.Text())
		if err != nil {
			return nil, plugin.Refusedf(at, "%s: %v", f.Path, err)
		}
		out = lines
	}
	return out, nil
}

// raised is the override of one line. Its file has to be one the rule fails in, and its number above the lowest the
// rules give the folder it is in: a line only ever raises a number.
func (b *building) raised(l ownLine, byFolder map[string][]override) (override, error) {
	var in string
	for folder := range byFolder {
		if under(l.Path, folder) && len(folder) > len(in) {
			in = folder
		}
	}
	group, name, _ := strings.Cut(complexity, "/")
	limit := 0
	for _, o := range byFolder[in] {
		s := o.Linter.Rules[group][name]
		if s.Level != fails {
			continue
		}
		var options map[string]int
		n := biomeNumber
		if json.Unmarshal(s.Options, &options) == nil && options[maxOption] > 0 {
			n = options[maxOption]
		}
		if limit == 0 || n < limit {
			limit = n
		}
	}
	switch {
	case limit == 0:
		return override{}, plugin.Refusedf("/own/0", "no rule fails on %s where %q stands, so no line can raise its number", complexity, l.Path)
	case l.Number <= limit:
		return override{}, plugin.Refusedf("/own/0", "%q is given %d, and the rules give %d there: a line only raises the number", l.Path, l.Number, limit)
	}
	o := override{Includes: []string{l.Path}}
	o.Linter.Rules = ruleSet{}
	o.Linter.Rules.set(complexity, setting{Level: fails, Options: json.RawMessage(fmt.Sprintf(`{%q:%d}`, maxOption, l.Number))})
	return o, nil
}

// asked checks one entry.
func asked(e wire.PresetEntry, at string) error {
	switch {
	case !keyed.MatchString(e.Key):
		return plugin.Refusedf(at+"/key", "%q is no rule of Biome's written as its group, a slash and its name", e.Key)
	case plugin.Given(e.Value) && e.Key != complexity:
		return plugin.Refusedf(at+"/value", "%q takes no value", e.Key)
	case !e.Off && e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning:
		return plugin.Refusedf(at+"/severity", "%q has the severity %q", e.Key, e.Severity)
	}
	if plugin.Given(e.Value) {
		if _, ok := number(e.Value); !ok {
			return plugin.Refusedf(at+"/value", "%q takes a whole number from 1", e.Key)
		}
	}
	if plugin.Given(e.Options) {
		var o map[string]any
		if json.Unmarshal(e.Options, &o) != nil {
			return plugin.Refusedf(at+"/options", "the options of %q are no object", e.Key)
		}
	}
	return nil
}

func number(v wire.Value) (int, bool) {
	n, err := strconv.Atoi(string(v))
	return n, err == nil && n > 0
}

type building struct {
	req    wire.BuildRequest
	keys   []string
	missed []wire.NotDone
}

func (b *building) miss(rule, what, why, folder string) {
	b.missed = append(b.missed, wire.NotDone{Rule: rule, What: what, Why: why, Folders: []string{folder}})
}

// under says whether folder is above itself or below it. The empty folder is the root.
func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// reaches says whether a decision on these folders holds in folder. No folder is everywhere.
func reaches(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// folders are the packages' and the decisions', each above those below it.
func (b *building) folders() []string {
	all := []string{""}
	for _, p := range b.req.Packages {
		all = append(all, p.Folder)
	}
	for _, l := range b.req.LeftOut {
		all = append(all, l.Folders...)
	}
	for _, l := range b.req.Level {
		all = append(all, l.Folders...)
	}
	for _, c := range b.req.Changed {
		all = append(all, c.Folders...)
	}
	// A path's folder sorts before what is below it.
	slices.Sort(all)
	return slices.Compact(all)
}

// owner is the package a folder's files belong to: the nearest at or above it.
func (b *building) owner(folder string) (wire.BuildPackage, bool) {
	var out wire.BuildPackage
	found := false
	for _, p := range b.req.Packages {
		if under(folder, p.Folder) && (!found || len(p.Folder) > len(out.Folder)) {
			out, found = p, true
		}
	}
	return out, found
}

// whole says whether an entry is for every file of its package.
func whole(e wire.BuildEntry) bool {
	return len(e.Exempt) == 0 && !slices.ContainsFunc(e.Files, func(f string) bool { return f != "repository" })
}

// globbed is a folder's name as a glob of itself alone. Biome takes a backslash before these and no others.
func globbed(folder string) string {
	var out strings.Builder
	for _, c := range folder {
		if strings.ContainsRune(`*?[]{}!\`, c) {
			out.WriteByte('\\')
		}
		out.WriteRune(c)
	}
	return out.String()
}

// within is a glob, counted from the repository's root, held to the files of folder. It is empty where the glob
// reaches none of them. Where that cannot be told, told is false and the glob is every file of the folder: the rule
// checks more, never less.
func within(folder, glob string) (held string, told bool) {
	all := path.Join(globbed(folder), "**")
	switch {
	case glob == "repository":
		return all, true
	case folder == "":
		return glob, true
	}
	names, parts := strings.Split(folder, "/"), strings.Split(glob, "/")
	for i, name := range names {
		switch {
		case i >= len(parts):
			return all, false
		case parts[i] == "**":
			// A name between the "**" and the file could stand for one of the folder's own.
			for _, part := range parts[i+1 : max(len(parts)-1, i+1)] {
				if part != "**" && (strings.ContainsAny(part, globMeta) || slices.Contains(names[i:], part)) {
					return all, false
				}
			}
			return path.Join(globbed(folder), strings.Join(parts[i:], "/")), true
		case parts[i] == name || parts[i] == "*":
		case strings.ContainsAny(parts[i], globMeta):
			return all, false
		default:
			return "", true
		}
	}
	if len(parts) == len(names) {
		return all, false
	}
	return path.Join(globbed(folder), strings.Join(parts[len(names):], "/")), true
}

func (b *building) folder(folder string) ([]override, error) {
	pkg, ok := b.owner(folder)
	all := ruleSet{}
	for _, key := range b.keys {
		all.set(key, setting{Level: off})
	}
	type group struct {
		includes []string
		rules    ruleSet
		said     map[string]setting
	}
	// The groups of globs that could not be told come first, so that the others stand over them.
	var untold, scoped []*group
	byFiles := map[string]*group{}
	plain := map[string]setting{}
	for _, e := range pkg.Entries {
		if !ok {
			break
		}
		to, said := all, plain
		if !whole(e) {
			var includes []string
			told := true
			for _, g := range e.Files {
				held, sure := within(folder, g)
				if !sure {
					told = false
					for _, r := range e.Rules {
						b.miss(r, "files", fmt.Sprintf("the plugin cannot tell what %q reaches in this folder, so %s checks every file in it", g, e.Key), folder)
					}
				}
				if held != "" {
					includes = append(includes, held)
				}
			}
			switch {
			case len(e.Files) == 0:
				includes = []string{path.Join(globbed(folder), "**")}
			case len(includes) == 0:
				// The entry is for no file of this folder.
				continue
			}
			// An exempt only takes files out of the includes before it, so it stands as it is written.
			for _, g := range e.Exempt {
				if g == "repository" {
					g = "**"
				}
				includes = append(includes, "!"+g)
			}
			id := strings.Join(includes, "\x00")
			if byFiles[id] == nil {
				byFiles[id] = &group{includes: includes, rules: ruleSet{}, said: map[string]setting{}}
				if told {
					scoped = append(scoped, byFiles[id])
				} else {
					untold = append(untold, byFiles[id])
				}
			}
			to, said = byFiles[id].rules, byFiles[id].said
		}
		s, err := b.setting(e, folder)
		if err != nil {
			return nil, err
		}
		// Of two entries of one key the one that fails wins.
		if was, had := said[e.Key]; had && (was.Level == fails || s.Level == off) {
			continue
		}
		said[e.Key] = s
		to.set(e.Key, s)
	}
	first := override{Includes: []string{path.Join(globbed(folder), "**")}}
	first.Linter.Rules = all
	out := []override{first}
	for _, g := range slices.Concat(untold, scoped) {
		o := override{Includes: g.includes}
		o.Linter.Rules = g.rules
		out = append(out, o)
	}
	return out, nil
}

// setting is an entry's rule in a folder, with what the project decided of the rules it holds.
func (b *building) setting(e wire.BuildEntry, folder string) (setting, error) {
	s := setting{Level: off}
	if e.Off {
		return s, nil
	}
	s.Level = fails
	// A warning fails a run under --error-on-warnings, and a trial must not: both are written as info.
	if e.Trial || e.Severity == wire.SeverityWarning {
		s.Level = info
	}
	options := map[string]any{}
	if plugin.Given(e.Options) {
		// asked has read them as an object.
		_ = json.Unmarshal(e.Options, &options)
	}
	if n, ok := number(e.Value); ok {
		options[maxOption] = n
	}
	var gone, low []string
	for _, r := range e.Rules {
		if slices.ContainsFunc(b.req.LeftOut, func(l wire.RuleLeftOut) bool { return l.Rule == r && reaches(l.Folders, folder) }) {
			gone = append(gone, r)
		}
		if slices.ContainsFunc(b.req.Level, func(l wire.RuleLevel) bool { return l.Rule == r && reaches(l.Folders, folder) }) {
			low = append(low, r)
		}
		for _, c := range b.req.Changed {
			if c.Rule != r || c.Key != e.Key || !reaches(c.Folders, folder) {
				continue
			}
			n, ok := number(c.Value)
			if e.Key != complexity || !ok {
				b.miss(r, "change", "the plugin changes only the number of "+complexity+", to a whole number from 1", folder)
				continue
			}
			options[maxOption] = n
		}
	}
	decided := len(slices.Compact(slices.Sorted(slices.Values(slices.Concat(gone, low)))))
	switch {
	case len(e.Rules) > 0 && len(gone) == len(e.Rules):
		return setting{Level: off}, nil
	case len(e.Rules) > 0 && decided == len(e.Rules):
		s.Level = info
	default:
		for _, r := range gone {
			b.miss(r, "leave-out", e.Key+" stays on for another rule", folder)
		}
		for _, r := range low {
			b.miss(r, "level-warn", e.Key+" stays as it is for another rule", folder)
		}
	}
	if len(options) > 0 {
		data, err := json.Marshal(options)
		if err != nil {
			return s, plugin.Bugf("the options of %s did not encode: %v", e.Key, err)
		}
		s.Options = data
	}
	return s, nil
}
