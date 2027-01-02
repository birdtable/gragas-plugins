package main

import (
	"cmp"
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
			if lacks(req.ToolVersion, e.Key) == "" {
				keys[e.Key] = true
			}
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

// miss names a part not carried out, once for a rule, a part and a folder.
func (b *building) miss(rule, what, why, folder string) {
	if slices.ContainsFunc(b.missed, func(m wire.NotDone) bool {
		return m.Rule == rule && m.What == what && slices.Equal(m.Folders, []string{folder})
	}) {
		return
	}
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
			if couldName(parts[i+1:], names[i:]) {
				return all, false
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

// couldName says whether what follows a "**" could stand for one of these folder names: gragas reads a glob that
// matches a folder as reaching the files in it. A plain "*" or "**" at the end means any file and no name.
func couldName(parts, names []string) bool {
	for i, part := range parts {
		switch {
		case part == "**":
		case i < len(parts)-1:
			if strings.ContainsAny(part, globMeta) || slices.Contains(names, part) {
				return true
			}
		case part != "*":
			if slices.ContainsFunc(names, func(name string) bool { return matches(part, name) }) {
				return true
			}
		}
	}
	return false
}

// matches says whether a part of a glob matches a name, braces read one level deep. A part it cannot read matches.
func matches(part, name string) bool {
	before, rest, open := strings.Cut(part, "{")
	if !open {
		ok, err := path.Match(part, name)
		return ok || err != nil
	}
	among, after, closed := strings.Cut(rest, "}")
	return !closed || slices.ContainsFunc(strings.Split(among, ","), func(a string) bool { return matches(before+a+after, name) })
}

// part is what one entry sets its rule to on some files, and what the project decided of the rules it holds.
type part struct {
	key      string
	includes []string
	set      setting
	decided  []decision
}

type decision struct{ rule, what string }

// strength orders two settings of one key: one that fails over one that does not, then the lower number.
func strength(a, b setting) int {
	number := func(s setting) int {
		var options map[string]any
		if json.Unmarshal(s.Options, &options) == nil {
			if n, ok := options[maxOption].(float64); ok {
				return int(n)
			}
		}
		return biomeNumber
	}
	level := func(s setting) int { return slices.Index([]string{off, info, fails}, s.Level) }
	return cmp.Or(cmp.Compare(level(a), level(b)), cmp.Compare(number(b), number(a)))
}

// meet says whether two lists of includes could hold one file. It is false only where no two of their globs can: a
// name of one differs from the other's before either has a pattern.
func meet(a, b []string) bool {
	apart := func(x, y string) bool {
		xs, ys := strings.Split(x, "/"), strings.Split(y, "/")
		for i := range min(len(xs), len(ys)) {
			if strings.ContainsAny(xs[i], globMeta) || strings.ContainsAny(ys[i], globMeta) {
				return false
			}
			if xs[i] != ys[i] {
				return true
			}
		}
		return false
	}
	positive := func(g string) bool { return !strings.HasPrefix(g, "!") }
	return slices.ContainsFunc(a, func(x string) bool {
		return positive(x) && slices.ContainsFunc(b, func(y string) bool { return positive(y) && !apart(x, y) })
	})
}

// layered are the overrides of one folder. The first turns every rule off; the parts follow from the weakest to the
// strictest, so that where two meet the stricter holds.
func layered(folder string, keys []string, parts []part) []override {
	all := path.Join(globbed(folder), "**")
	first := override{Includes: []string{all}}
	first.Linter.Rules = ruleSet{}
	for _, key := range keys {
		first.Linter.Rules.set(key, setting{Level: off})
	}
	parts = slices.DeleteFunc(slices.Clone(parts), func(p part) bool { return p.set.Level == off })
	slices.SortStableFunc(parts, func(a, b part) int { return strength(a.set, b.set) })
	out := []override{first}
	seen := map[string]bool{}
	for _, p := range parts {
		// The weakest of a key can stand in the first override, where it is for the whole folder.
		whole := !seen[p.key] && slices.Equal(p.includes, first.Includes)
		seen[p.key] = true
		switch last := len(out) - 1; {
		case whole:
			first.Linter.Rules.set(p.key, p.set)
		case last > 0 && slices.Equal(out[last].Includes, p.includes):
			out[last].Linter.Rules.set(p.key, p.set)
		default:
			o := override{Includes: p.includes}
			o.Linter.Rules = ruleSet{}
			o.Linter.Rules.set(p.key, p.set)
			out = append(out, o)
		}
	}
	return out
}

func (b *building) folder(folder string) ([]override, error) {
	pkg, ok := b.owner(folder)
	var parts []part
	for _, e := range pkg.Entries {
		if !ok {
			break
		}
		if why := lacks(b.req.ToolVersion, e.Key); why != "" {
			for _, r := range e.Rules {
				if !e.Off {
					b.miss(r, "version", fmt.Sprintf("Biome %s has no rule %s, which %s, so the rule is not held", b.req.ToolVersion, e.Key, why), pkg.Folder)
				}
			}
			continue
		}
		includes := []string{path.Join(globbed(folder), "**")}
		var untold []string
		if !whole(e) {
			var held []string
			for _, g := range e.Files {
				in, told := within(folder, g)
				if !told {
					untold = append(untold, g)
				}
				if in == "" {
					continue
				}
				held = append(held, in)
				// gragas reads a glob that matches a folder as reaching the files in it. Biome matches a file's own path only.
				if path.Base(in) != "**" {
					held = append(held, in+"/*")
				}
			}
			switch {
			case len(e.Files) == 0:
			case len(held) == 0:
				// The entry is for no file of this folder.
				continue
			default:
				includes = held
			}
			// An exempt only takes files out of the includes before it, so it stands as it is written.
			for _, g := range e.Exempt {
				if g == "repository" {
					g = "**"
				}
				includes = append(includes, "!"+g)
			}
		}
		s, decided, err := b.setting(e, folder)
		if err != nil {
			return nil, err
		}
		if s.Level != off {
			for _, g := range untold {
				for _, r := range e.Rules {
					b.miss(r, "files", fmt.Sprintf("the plugin cannot tell what %q reaches in this folder, so %s checks every file in it", g, e.Key), folder)
				}
			}
		}
		parts = append(parts, part{key: e.Key, includes: includes, set: s, decided: decided})
	}
	// A decision that loosens one entry does not loosen a stricter one of the same key on the same files.
	for _, p := range parts {
		if !slices.ContainsFunc(parts, func(q part) bool {
			return q.key == p.key && strength(q.set, p.set) > 0 && meet(p.includes, q.includes)
		}) {
			continue
		}
		for _, d := range p.decided {
			b.miss(d.rule, d.what, p.key+" stays stricter where another rule holds the same files", folder)
		}
	}
	return layered(folder, b.keys, parts), nil
}

// setting is an entry's rule in a folder, with what the project decided of the rules it holds, and the decisions that
// are for one of them.
func (b *building) setting(e wire.BuildEntry, folder string) (setting, []decision, error) {
	s := setting{Level: off}
	if e.Off {
		return s, nil, nil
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
	entrys, given := number(e.Value)
	if !given {
		entrys = biomeNumber
		if n, ok := options[maxOption].(float64); ok {
			entrys = int(n)
		}
	}
	var decided []decision
	var gone, low []string
	numbers := map[string]int{}
	for _, r := range e.Rules {
		if slices.ContainsFunc(b.req.LeftOut, func(l wire.RuleLeftOut) bool { return l.Rule == r && reaches(l.Folders, folder) }) {
			gone = append(gone, r)
			decided = append(decided, decision{r, "leave-out"})
		}
		if slices.ContainsFunc(b.req.Level, func(l wire.RuleLevel) bool { return l.Rule == r && reaches(l.Folders, folder) }) {
			low = append(low, r)
			decided = append(decided, decision{r, "level-warn"})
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
			numbers[r] = n
			if n > entrys {
				decided = append(decided, decision{r, "change"})
			}
		}
	}
	// Of the rules that stay on, the lowest number holds: one raised for a rule is not another's.
	lowest := 0
	for _, r := range e.Rules {
		n, changed := numbers[r]
		if !changed {
			n = entrys
		}
		if !slices.Contains(gone, r) && (lowest == 0 || n < lowest) {
			lowest = n
		}
	}
	for _, r := range e.Rules {
		if n, changed := numbers[r]; changed && lowest > 0 && n > lowest {
			b.miss(r, "change", e.Key+" keeps the lower number of another rule", folder)
		}
	}
	switch {
	case len(numbers) > 0 && lowest > 0:
		options[maxOption] = lowest
	case given:
		options[maxOption] = entrys
	}
	over := len(slices.Compact(slices.Sorted(slices.Values(slices.Concat(gone, low)))))
	switch {
	case len(e.Rules) > 0 && len(gone) == len(e.Rules):
		return setting{Level: off}, decided, nil
	case len(e.Rules) > 0 && over == len(e.Rules):
		s.Level = info
		for _, r := range gone {
			b.miss(r, "leave-out", e.Key+" is still reported, at info, for another rule", folder)
		}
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
			return s, nil, plugin.Bugf("the options of %s did not encode: %v", e.Key, err)
		}
		s.Options = data
	}
	return s, decided, nil
}
