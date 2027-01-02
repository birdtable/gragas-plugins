package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Build writes, for each package, the config the package's own Stylelint config extends: the rule book's entries, then
// what a project decided for some folders as overrides. gragas settles everything before the call, so no plugin decides
// who wins, and the same call gives the same bytes.

const (
	shownName = "stylelint.shown.json"
	// ownName is the config a line is added to in a folder that has none.
	ownName = ".stylelintrc.json"
	// whatEntry, whatWarn and whatChange are the parts of a rule that may not be done.
	whatEntry  = "the entry"
	whatWarn   = "the warning level"
	whatChange = "change-folder"
	whatLeft   = "leaving out"
)

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// holds reports whether a decision over folders holds in all of folder. No folder named is the whole project.
func holds(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// inside is a glob from the repository's root as the config in folder reads it: Stylelint resolves the globs of an
// extended file against the folder of the config that extends it.
func inside(folder, glob string) string {
	if folder == "" || strings.HasPrefix(glob, "**/") {
		return glob
	}
	if rest, ok := strings.CutPrefix(glob, folder+"/"); ok {
		return rest
	}
	return strings.Repeat("../", strings.Count(folder, "/")+1) + glob
}

// globbed is the folder as a glob of itself alone: a folder's name can hold what a glob reads as its own.
func globbed(folder string) string {
	var b strings.Builder
	for _, c := range folder {
		if strings.ContainsRune(`*?[]{}()!+@|\`, c) {
			b.WriteByte('\\')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// folderGlob is all of a folder below the package, as the package's config reads it. The names are escaped after the
// package's part is cut off, so an escaped name never has to be matched against a plain one.
func folderGlob(pkg, folder string) string {
	if pkg != "" {
		folder = strings.TrimPrefix(folder, pkg+"/")
	}
	return globbed(folder) + "/**"
}

// target is the built file of a package as the config in its folder names it.
func target(folder string) string {
	to := path.Join(presetsDir, folder, builtName)
	if folder == "" {
		return "./" + to
	}
	return strings.Repeat("../", strings.Count(folder, "/")+1) + to
}

// ownFile is the project's Stylelint config in a folder, the one a line is added to: the first Stylelint looks for.
func ownFile(own []wire.File, folder string) string {
	for _, name := range configNames {
		file := path.Join(folder, name)
		if slices.ContainsFunc(own, func(f wire.File) bool { return f.Path == file }) {
			return file
		}
	}
	return path.Join(folder, ownName)
}

// without reports whether a rule runs in none of folder: left out there, or at report.
func without(req wire.BuildRequest, rule, folder string) bool {
	return slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == rule && holds(d.Folders, folder) }) ||
		slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
			return l.Level == wire.SetReport && l.Rule == rule && holds(l.Folders, folder)
		})
}

func warned(req wire.BuildRequest, rule, folder string) bool {
	return slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
		return l.Level == wire.SetWarn && l.Rule == rule && holds(l.Folders, folder)
	})
}

// group is the entries of a package that hold in the same files, each with its place among the package's.
type group struct {
	files, exempt []string
	entries       []wire.PresetEntry
	at            []int
}

// built is one package's build: the request, the package's place in it and what is not done.
type built struct {
	req    wire.BuildRequest
	pkg    int
	missed *notDone
	// off is each folder below the package that its config switches rules off in, and those rules
	off map[string][]string
}

// live is the rules of an entry that run in folder, and whether the entry is there for any.
func (b built) live(e wire.PresetEntry, folder string) ([]string, bool) {
	live := slices.DeleteFunc(slices.Clone(e.Rules), func(rule string) bool { return without(b.req, rule, folder) })
	return live, len(e.Rules) == 0 || len(live) > 0
}

// valued is an entry with the value the project gave it in folder. Where the entry has options and no value, gragas
// puts the project's value in the options' place: an object goes there, and anything else cannot and is not done.
func (b built) valued(e wire.PresetEntry, live []string, folder string) wire.PresetEntry {
	for _, c := range b.req.Changed {
		if c.Key == e.Key && c.Target == e.Target && slices.Contains(live, c.Rule) && holds(c.Folders, folder) {
			switch {
			case len(e.Value) > 0 || len(e.Options) == 0:
				e.Value = c.Value
			case bytes.HasPrefix(bytes.TrimSpace(c.Value), []byte("{")):
				e.Options = c.Value
			default:
				b.missed.add([]string{c.Rule}, whatChange, b.named(folder), "the options of "+e.Key+" are an object, and "+string(c.Value)+" cannot take their place")
			}
		}
	}
	return e
}

// withheld says what an entry of some files has in folder that those files cannot be given there: a value the project
// changed in that folder, and a level of warning. An entry nothing was asked of has neither.
func (b built) withheld(e wire.PresetEntry, folder, why string) {
	at := b.req.Packages[b.pkg].Folder
	live, _ := b.live(e, folder)
	if v := b.valued(e, live, folder); string(v.Value) != string(e.Value) || string(v.Options) != string(e.Options) {
		asked := slices.DeleteFunc(slices.Clone(live), func(rule string) bool {
			return !slices.ContainsFunc(b.req.Changed, func(c wire.RuleChange) bool {
				return c.Rule == rule && c.Key == e.Key && c.Target == e.Target &&
					len(c.Folders) > 0 && !slices.Contains(c.Folders, "") && holds(c.Folders, folder)
			})
		})
		b.missed.add(asked, whatChange, []string{folder}, why)
	}
	// a part has no severity of its own, which in says
	_, _, isPart := splitPart(e.Key)
	quiet := func(f string) bool {
		rules, _ := b.live(e, f)
		return len(rules) > 0 && !slices.ContainsFunc(rules, func(r string) bool { return !warned(b.req, r, f) })
	}
	if !e.Off && !e.Trial && !isPart && e.Severity != wire.SeverityWarning && quiet(folder) && !quiet(at) {
		b.missed.add(live, whatWarn, []string{folder}, why)
	}
}

// stands is a group as the project's decisions leave it in the package's folder. What is left out there is left out
// below it too, so no later step needs those entries, and two sets are compared as they will be written.
func (b built) stands(g group) group {
	folder := b.req.Packages[b.pkg].Folder
	out := group{files: g.files, exempt: g.exempt}
	for i, e := range g.entries {
		if live, there := b.live(e, folder); there {
			out.entries, out.at = append(out.entries, b.valued(e, live, folder)), append(out.at, g.at[i])
		}
	}
	return out
}

// in is the config of a group's entries as they hold in folder: without the rules left out there, with the values
// changed and the levels set there. An entry two rules share stays while one of them needs it, and goes to warning where
// every one that needs it does.
func (b built) in(g group, folder string) (map[string]any, error) {
	var entries []wire.PresetEntry
	var at []int
	for i, e := range g.entries {
		live, there := b.live(e, folder)
		if !there {
			continue
		}
		for _, rule := range e.Rules {
			if !slices.Contains(live, rule) {
				b.missed.add([]string{rule}, whatLeft, b.named(folder), e.Key+" stays for another rule that needs it")
			}
		}
		e = b.valued(e, live, folder)
		quiet := slices.DeleteFunc(slices.Clone(live), func(rule string) bool { return !warned(b.req, rule, folder) })
		// a part of a shared setting has no severity of its own
		_, _, isPart := splitPart(e.Key)
		why := ""
		switch {
		case len(quiet) == 0 || e.Off || e.Severity == wire.SeverityWarning:
		case isPart:
			why = e.Key + " is a part of a setting that has one severity"
		case len(quiet) == len(live):
			e.Severity = wire.SeverityWarning
		default:
			why = e.Key + " stays an error for another rule"
		}
		if why != "" {
			b.missed.add(quiet, whatWarn, b.named(folder), why)
		}
		entries, at = append(entries, e), append(at, g.at[i])
	}
	config, missed, err := settings(entries)
	if err != nil {
		return nil, ofPackage(b.pkg, at, err)
	}
	for _, d := range missed {
		b.missed.add([]string{d.Rule}, d.What, b.named(b.req.Packages[b.pkg].Folder), d.Why)
	}
	return config, nil
}

// readIn is the rules of the package that its config still reads in a folder below it.
func (b built) readIn(folder string) []string {
	var rules []string
	for _, e := range b.req.Packages[b.pkg].Entries {
		rule, _, _ := strings.Cut(e.Key, ":")
		off := false
		for f, there := range b.off {
			off = off || under(folder, f) && slices.Contains(there, rule)
		}
		if !off {
			rules = append(rules, e.Rules...)
		}
	}
	return rules
}

// named is a folder as what is not done names it: none is the whole project.
func (built) named(folder string) []string {
	if folder == "" {
		return []string{}
	}
	return []string{folder}
}

// decidedBelow is the folders below a package that a decision names, the shallow ones first, so a deeper one is set
// last.
func decidedBelow(req wire.BuildRequest, pkg string) []string {
	var all [][]string
	for _, d := range req.LeftOut {
		all = append(all, d.Folders)
	}
	for _, l := range req.Level {
		all = append(all, l.Folders)
	}
	for _, c := range req.Changed {
		all = append(all, c.Folders)
	}
	var out []string
	for _, folders := range all {
		for _, f := range folders {
			if f != pkg && under(f, pkg) {
				out = append(out, f)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		if n := strings.Count(a, "/") - strings.Count(b, "/"); n != 0 {
			return n
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(out)
}

func rulesOf(config map[string]any) map[string]any {
	rules, _ := config["rules"].(map[string]any)
	return rules
}

// differing is the settings of here that are not as in base, a rule gone being null.
func differing(base, here map[string]any) map[string]any {
	a, b := rulesOf(base), rulesOf(here)
	rules := map[string]any{}
	for key := range a {
		if _, ok := b[key]; !ok {
			rules[key] = nil
		}
	}
	for key, value := range b {
		if was, ok := a[key]; !ok || !reflect.DeepEqual(was, value) {
			rules[key] = value
		}
	}
	out := map[string]any{}
	if len(rules) > 0 {
		out["rules"] = rules
	}
	if !reflect.DeepEqual(base[directives], here[directives]) {
		out[directives] = here[directives]
		if here[directives] == nil {
			out[directives] = false
		}
	}
	return out
}

// groups is a package's entries by the files they hold in: first those of every file, then the others as they come.
func groups(pkg wire.BuildPackage) (group, []group) {
	var plain group
	var scoped []group
	for i, e := range pkg.Entries {
		g := &plain
		if len(e.Files)+len(e.Exempt) > 0 {
			n := slices.IndexFunc(scoped, func(g group) bool { return slices.Equal(g.files, e.Files) && slices.Equal(g.exempt, e.Exempt) })
			if n < 0 {
				n, scoped = len(scoped), append(scoped, group{files: e.Files, exempt: e.Exempt})
			}
			g = &scoped[n]
		}
		g.entries, g.at = append(g.entries, e.PresetEntry), append(g.at, i)
	}
	return plain, scoped
}

// config is the config of the package, nil where no rule of it runs anywhere in it.
func (b built) config() (map[string]any, error) {
	pkg := b.req.Packages[b.pkg]
	plain, scoped := groups(pkg)
	plain = b.stands(plain)
	for i := range scoped {
		scoped[i] = b.stands(scoped[i])
	}
	config, err := b.in(plain, pkg.Folder)
	if err != nil {
		return nil, err
	}
	var overrides []map[string]any
	globs := func(list []string) []string {
		out := []string{}
		for _, g := range list {
			out = append(out, inside(pkg.Folder, g))
		}
		return out
	}
	b.overlapping(scoped)
	if err := b.taken(scoped); err != nil {
		return nil, err
	}
	for i, g := range scoped {
		here, err := b.in(b.joined(plain, g), pkg.Folder)
		if err != nil {
			return nil, err
		}
		if len(rulesOf(here)) == 0 && here[directives] == nil {
			continue
		}
		here["files"] = []string{"**/*"}
		if len(g.files) > 0 {
			here["files"] = globs(g.files)
		}
		overrides = append(overrides, here)
		// Stylelint's overrides have no exclusion, so the exempt files take a later object that puts back what holds in
		// every file, and switches off the rest
		if len(g.exempt) > 0 {
			back, err := b.back(config, here, scoped, i)
			if err != nil {
				return nil, err
			}
			if back != nil {
				back["files"] = globs(g.exempt)
				overrides = append(overrides, back)
			}
		}
	}
	below := decidedBelow(b.req, pkg.Folder)
	// Of a scoped entry, a folder can only switch a rule off: a later override does that. Another value would need
	// "these files within that folder", which Stylelint cannot name.
	for i, g := range scoped {
		was, err := b.in(g, pkg.Folder)
		if err != nil {
			return nil, err
		}
		for _, f := range below {
			here, err := b.in(g, f)
			if err != nil {
				return nil, err
			}
			every, err := b.in(plain, f)
			if err != nil {
				return nil, err
			}
			// sharedIn sees to these
			mine := parted(g)
			for _, rule := range mine {
				delete(rulesOf(was), rule)
			}
			off := map[string]any{}
			changed := !reflect.DeepEqual(was[directives], here[directives])
			for rule, value := range rulesOf(was) {
				now, ok := rulesOf(here)[rule]
				switch {
				case !ok || now == nil && value != nil:
					kept := rulesOf(every)[rule] != nil
					if !kept {
						if kept, err = b.held(scoped, i, rule, f); err != nil {
							return nil, err
						}
					}
					switch {
					case !kept:
						off[rule] = nil
					// of a shared setting with parts, sharedIn says it
					case !slices.Contains(parted(scoped...), rule):
						b.stays(g, rule, f)
					}
				case !reflect.DeepEqual(now, value):
					changed = true
				}
			}
			if len(off) > 0 {
				b.off[f] = append(b.off[f], slices.Collect(maps.Keys(off))...)
				overrides = append(overrides, map[string]any{"files": []string{folderGlob(pkg.Folder, f)}, "rules": off})
			}
			if !changed {
				continue
			}
			for _, e := range g.entries {
				if rule, _ := sets(e.Key); slices.Contains(mine, rule) {
					continue
				}
				why := e.Key + " holds in some files only, and Stylelint cannot name those files within a folder"
				// no override and no stays say that the directives' setting is still on here
				if _, there := b.live(e, f); !there && e.Key == directives {
					b.missed.add(e.Rules, whatLeft, []string{f}, why)
					continue
				}
				b.withheld(e, f, why)
			}
		}
	}
	// what holds in every file of each folder written so far
	standing := map[string]map[string]any{pkg.Folder: config}
	for _, f := range below {
		here, err := b.in(plain, f)
		if err != nil {
			return nil, err
		}
		// against the folder above it that is written, else the package
		above := pkg.Folder
		for _, o := range below {
			if o != f && under(f, o) {
				above = o
			}
		}
		base := standing[above]
		if err := b.keep(base, here, plain, scoped, f); err != nil {
			return nil, err
		}
		standing[f] = here
		diff := differing(base, here)
		if err := b.replaced(diff, scoped, f); err != nil {
			return nil, err
		}
		if err := b.sharedIn(diff, here, scoped, above, f); err != nil {
			return nil, err
		}
		if len(diff) > 0 {
			diff["files"] = []string{folderGlob(pkg.Folder, f)}
			overrides = append(overrides, diff)
		}
	}
	if len(overrides) > 0 {
		config["overrides"] = overrides
	}
	if len(rulesOf(config)) == 0 && config[directives] == nil && len(overrides) == 0 {
		return nil, nil
	}
	return config, nil
}

// since18 are the rules Stylelint has from 18.0.0 on. Below it each is an unknown rule, which makes every file red.
var since18 = []string{
	"at-charset-rule-no-invalid", "declaration-property-custom-property-allowed-list", "value-no-invalid",
	"value-type-custom-property-required-list",
}

// gone18 are the rules Stylelint 17 has and 18 dropped, unknown from 18.0.0 on.
var gone18 = []string{"declaration-block-single-line-max-declarations"}

// known is the packages without the entries whose rule the version lacks, each named as not held.
func known(version string, packages []wire.BuildPackage, missed *notDone) []wire.BuildPackage {
	lacks := gone18
	if strings.HasPrefix(version, "17.") {
		lacks = since18
	}
	out := slices.Clone(packages)
	for i, pkg := range out {
		out[i].Entries = slices.DeleteFunc(slices.Clone(pkg.Entries), func(e wire.BuildEntry) bool {
			rule, _, _ := strings.Cut(e.Key, ":")
			if !slices.Contains(lacks, rule) {
				return false
			}
			if !e.Off {
				missed.add(e.Rules, whatEntry, []string{pkg.Folder}, "Stylelint "+version+" has no rule "+rule+", so nothing holds it")
			}
			return true
		})
	}
	return out
}

// notDone gathers what is not done, each thing once.
type notDone struct{ list []wire.NotDone }

func (n *notDone) add(rules []string, what string, folders []string, why string) {
	for _, rule := range rules {
		d := wire.NotDone{Rule: rule, What: what, Folders: folders, Why: why}
		if !slices.ContainsFunc(n.list, func(o wire.NotDone) bool { return reflect.DeepEqual(o, d) }) {
			n.list = append(n.list, d)
		}
	}
}

// ofPackage moves a refusal of one group's entries to where they stand in the request.
func ofPackage(pkg int, at []int, err error) error {
	refused, ok := err.(*wire.Error)
	if !ok {
		return err
	}
	rest, ok := strings.CutPrefix(refused.Path, "/entries")
	if !ok {
		return err
	}
	moved := *refused
	moved.Path = "/packages/" + strconv.Itoa(pkg) + "/entries"
	if rest != "" {
		n, member, _ := strings.Cut(rest[1:], "/")
		i, bad := strconv.Atoi(n)
		if bad != nil || i >= len(at) {
			return plugin.Bugf("the refusal points at %s, which is no entry", refused.Path)
		}
		moved.Path += "/" + strconv.Itoa(at[i])
		if member != "" {
			moved.Path += "/" + member
		}
	}
	return &moved
}

// shownFile is the second file, which Stylelint never loads: the rules at report, and the values that wait for a person.
func shownFile(req wire.BuildRequest, alone bool) (string, error) {
	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	// alone: no config is written, and a build answers at least one file.
	if !alone && len(report)+len(req.Shown) == 0 {
		return "", nil
	}
	b, err := json.MarshalIndent(struct {
		Report []wire.RuleLevel  `json:"report"`
		Shown  []wire.RuleChange `json:"shown"`
	}{report, append([]wire.RuleChange{}, req.Shown...)}, "", "  ")
	if err != nil {
		return "", plugin.Bugf("the shown file does not marshal: %v", err)
	}
	return string(b) + "\n", nil
}

// Build is the config of each package, the line that names it and what is only shown.
func (Stylelint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}}
	missed := &notDone{list: []wire.NotDone{}}
	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			missed.add([]string{c.Rule}, whatChange, append([]string{}, c.Folders...), "no entry of "+c.Key+" holds the rule")
		}
	}
	order := make([]int, len(req.Packages))
	for i := range order {
		order[i] = i
	}
	req.Packages = known(req.ToolVersion, req.Packages, missed)
	slices.SortFunc(order, func(a, b int) int { return strings.Compare(req.Packages[a].Folder, req.Packages[b].Folder) })
	// the folders written so far, and the config of each: a folder's parents sort before it
	wrote := map[string]built{}
	for _, i := range order {
		folder := req.Packages[i].Folder
		b := built{req: req, pkg: i, missed: missed, off: map[string][]string{}}
		config, err := b.config()
		if err != nil {
			return wire.BuildResponse{}, err
		}
		if config == nil {
			// with no config of its own, the folder is read with the one above it
			for _, above := range slices.Sorted(maps.Keys(wrote)) {
				if under(folder, above) {
					missed.add(wrote[above].readIn(folder), "exempt", []string{folder}, "no rule of this folder's own is written, so Stylelint reads the config above it")
				}
			}
			continue
		}
		text, err := written(req.Mark, config)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		wrote[folder] = b
		out.Files = append(out.Files, wire.BuiltFile{Path: path.Join(folder, builtName), Text: text, Role: wire.RoleBuilt, Folder: folder})
		out.Lines = append(out.Lines, wire.AddLine{Folder: folder, File: ownFile(req.Own, folder), At: "/extends", Form: wire.FormList, Target: target(folder)})
	}
	shown, err := shownFile(req, len(out.Files) == 0)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: shown, Role: wire.RoleShown})
	}
	out.NotDone = missed.list
	return out, nil
}
