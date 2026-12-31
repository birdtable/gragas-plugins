package main

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// reserved are option names a preset entry may not set: the entry's own members, and the day, which is the run's own.
var reserved = []string{"rules", "level", "files", "exempt", "today"}

// rank orders the levels, the strictest highest.
var rank = map[wire.Severity]int{wire.SeverityInfo: 1, wire.SeverityWarning: 2, wire.SeverityError: 3}

// item is one package's entry, with the project's decisions applied to it.
type item struct {
	folder  string
	off     bool
	level   wire.Severity
	rules   []string
	files   []string // empty is everywhere
	exempt  []string
	options string
	at      string
}

// check is one member of checks.json, without its options.
type check struct {
	Rules   []string
	Level   wire.Severity
	Files   []string
	Exempt  []string
	Options map[string]jsontext.Value
}

// notDone gathers what the file does not carry out, each once.
type notDone []wire.NotDone

func (n *notDone) add(rule, what, why string, folders []string) {
	d := wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why}
	for _, have := range *n {
		if have.Rule == d.Rule && have.What == d.What && have.Why == d.Why && slices.Equal(have.Folders, d.Folders) {
			return
		}
	}
	*n = append(*n, d)
}

// Build writes one checks.json at the root from the entries of every package. The checkers take one config for the
// repository, so a folder's entry is held by its globs, and where they cannot say a thing the file checks more, not
// less, and names it.
func (Checks) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own: the pin names the places a check reads and, under skip, the rules left out: delete project.json")
	}
	missed := notDone{}
	items := map[string][]item{}
	named := map[string]bool{}
	for p, pkg := range req.Packages {
		for i, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", p, i)
			if !key.MatchString(e.Key) {
				return wire.BuildResponse{}, plugin.Refusedf(at+"/key", "%q is not check/part", e.Key)
			}
			if len(e.Value) > 0 {
				return wire.BuildResponse{}, plugin.Refusedf(at+"/value", "%q takes options, not a value", e.Key)
			}
			options, err := optionsOf(at, e.Options)
			if err != nil {
				return wire.BuildResponse{}, err
			}
			for _, r := range e.Rules {
				named[r] = true
			}
			it := item{folder: pkg.Folder, off: e.Off, level: e.Severity, rules: slices.Clone(e.Rules), options: options, at: at + "/options"}
			if e.Trial && !e.Off {
				it.level = wire.SeverityWarning
			}
			if !e.Off {
				if _, ok := rank[it.level]; !ok {
					return wire.BuildResponse{}, plugin.Refusedf(at+"/severity", "%q has the severity %q", e.Key, e.Severity)
				}
				if len(e.Rules) == 0 {
					return wire.BuildResponse{}, plugin.Refusedf(at+"/rules", "%q holds no rule, and a check names the rules it is for", e.Key)
				}
				it.scope(e, &missed)
				it.decide(req, &missed)
			}
			items[e.Key] = append(items[e.Key], it)
		}
	}
	for _, c := range req.Changed {
		if named[c.Rule] {
			missed.add(c.Rule, "change", "a check has no setting a project's value can change", c.Folders)
		}
	}

	checks := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(items)) {
		c, err := merge(k, items[k], &missed)
		if err != nil {
			return wire.BuildResponse{}, err
		}
		if c == nil {
			continue
		}
		m := map[string]any{"rules": c.Rules, "level": c.Level, "files": c.Files, "exempt": c.Exempt}
		for name, v := range c.Options {
			m[name] = v
		}
		checks[k] = m
	}

	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}}
	add := func(name string, role wire.Role, v any) error {
		text, err := json.Marshal(v, json.Deterministic(true), jsontext.WithIndent("  "))
		if err != nil {
			return err
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: name, Text: string(text) + "\n", Role: role})
		return nil
	}
	if len(checks) > 0 {
		if err := add(configName, wire.RoleBuilt, map[string]any{"checks": checks}); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	// A build answers a file at least: with no check left, the shown one says so.
	if len(req.Shown) > 0 || len(checks) == 0 {
		shown := struct {
			Shown []wire.RuleChange `json:"shown"`
		}{append([]wire.RuleChange{}, req.Shown...)}
		if err := add(shownName, wire.RoleShown, shown); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	out.NotDone = missed
	return out, nil
}

// optionsOf is an entry's options in one written form, "" for none.
func optionsOf(at string, v wire.Value) (string, error) {
	if len(v) == 0 {
		return "", nil
	}
	var m map[string]jsontext.Value
	if err := json.Unmarshal(v, &m); err != nil || m == nil {
		return "", plugin.Refusedf(at+"/options", "options are an object")
	}
	for _, name := range slices.Sorted(maps.Keys(m)) {
		if slices.Contains(reserved, name) {
			return "", plugin.Refusedf(at+"/options", "an option may not be named %q", name)
		}
		if fault, ok := forms[name]; ok {
			if why := fault(m[name]); why != "" {
				return "", plugin.Refusedf(at+"/options", "the option %q: %s", name, why)
			}
		}
	}
	if why := unplaced(m); why != "" {
		return "", plugin.Refusedf(at+"/options", "the option %q: %s", "one", why)
	}
	if len(m) == 0 {
		return "", nil
	}
	for name, value := range m {
		if err := value.Canonicalize(); err != nil {
			return "", plugin.Refusedf(at+"/options", "the option %q: %v", name, err)
		}
		m[name] = value
	}
	text, err := json.Marshal(m, json.Deterministic(true))
	return string(text), err
}

// inside is glob held to folder, or false where it cannot reach a file of it or cannot be held.
func inside(glob, folder string) (string, bool) {
	switch {
	case folder == "" || strings.HasPrefix(glob, folder+"/"):
		return glob, true
	case strings.HasPrefix(glob, "**/"):
		return folder + "/" + glob, true
	}
	return "", false
}

// scope sets the files and exempt globs of an entry, held to its folder.
func (it *item) scope(e wire.BuildEntry, missed *notDone) {
	all := false
	for _, g := range e.Files {
		if g == "repository" {
			all = true
			continue
		}
		if held, ok := inside(g, it.folder); ok {
			it.files = append(it.files, held)
		} else {
			// Every file of the folder is more than what was asked, never less.
			all = true
			for _, r := range it.rules {
				missed.add(r, "files", "a glob of the entry cannot be held to the folder, so all of the folder is checked", []string{it.folder})
			}
		}
	}
	if all || len(e.Files) == 0 {
		it.files = nil
		if it.folder != "" {
			it.files = []string{it.folder + "/**"}
		}
	}
	for _, g := range e.Exempt {
		if held, ok := inside(g, it.folder); ok {
			it.exempt = append(it.exempt, held)
		} else {
			for _, r := range it.rules {
				missed.add(r, "exempt", "an exempt glob cannot be held to the folder, so its files are checked", []string{it.folder})
			}
		}
	}
}

// everywhere is whether a decision's folders name the whole of the entry's folder.
func everywhere(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool {
		return f == "" || f == folder || strings.HasPrefix(folder, f+"/")
	})
}

// decide applies what the project decided of the entry's rules. A check is one for all its rules, so only what
// holds for every one of them changes it.
func (it *item) decide(req wire.BuildRequest, missed *notDone) {
	var kept, gone []string
	folders := map[string]map[string]bool{} // folder to the rules left out of it
	for _, r := range it.rules {
		out := false
		for _, l := range req.LeftOut {
			if l.Rule != r {
				continue
			}
			if everywhere(l.Folders, it.folder) {
				out = true
				continue
			}
			for _, f := range l.Folders {
				if it.folder == "" || strings.HasPrefix(f, it.folder+"/") {
					if folders[f] == nil {
						folders[f] = map[string]bool{}
					}
					folders[f][r] = true
				}
			}
		}
		if out {
			gone = append(gone, r)
		} else {
			kept = append(kept, r)
		}
	}
	if len(kept) == 0 {
		it.off = true
		return
	}
	it.rules = kept
	for _, r := range gone {
		missed.add(r, "leave-out", "the check still runs for the other rules it is for", nil)
	}
	for _, f := range slices.Sorted(maps.Keys(folders)) {
		if len(folders[f]) == len(kept) {
			it.exempt = append(it.exempt, f+"/**")
			continue
		}
		for _, r := range slices.Sorted(maps.Keys(folders[f])) {
			missed.add(r, "leave-out", "the check still runs for the other rules it is for", []string{f})
		}
	}

	var lowest, asked []wire.RuleLevel
	for _, r := range kept {
		var here *wire.RuleLevel
		for _, l := range req.Level {
			if l.Rule != r {
				continue
			}
			asked = append(asked, l)
			// Of two decisions for one rule, the stricter holds.
			if everywhere(l.Folders, it.folder) && (here == nil || l.Level == wire.SetWarn) {
				here = &l
			}
		}
		if here != nil {
			lowest = append(lowest, *here)
		}
	}
	if len(lowest) == len(kept) {
		to := wire.SeverityInfo
		for _, l := range lowest {
			if l.Level == wire.SetWarn {
				to = wire.SeverityWarning
			}
		}
		if rank[to] < rank[it.level] {
			it.level = to
		}
		return
	}
	for _, l := range asked {
		missed.add(l.Rule, "level", "a check has one level for all its rules, and here not every one of them is lowered", l.Folders)
	}
}

// reaches is whether glob may name a file of folder.
func reaches(glob, folder string) bool {
	lit := glob
	if i := strings.IndexAny(glob, "*?"); i >= 0 {
		lit = glob[:i]
	}
	return strings.HasPrefix(lit, folder+"/") || (lit != glob && strings.HasPrefix(folder+"/", lit))
}

// below is whether folder a is b or lies in it.
func below(a, b string) bool { return b == "" || a == b || strings.HasPrefix(a, b+"/") }

// merge is one check from the entries of every package for a key, or nil where it is off in all of them.
func merge(k string, items []item, missed *notDone) (*check, error) {
	var on []item
	for _, it := range items {
		if !it.off {
			on = append(on, it)
		}
	}
	if len(on) == 0 {
		return nil, nil
	}
	c := &check{Level: on[0].level, Files: []string{}, Exempt: []string{}}
	all := false
	for _, it := range on {
		if it.options != on[0].options {
			return nil, plugin.Refusedf(it.at, "%q has other options here than in another package, and one file holds one set", k)
		}
		if rank[it.level] > rank[c.Level] {
			c.Level = it.level
		}
		c.Rules = append(c.Rules, it.rules...)
		c.Files = append(c.Files, it.files...)
		all = all || len(it.files) == 0
	}
	if on[0].options != "" {
		if err := json.Unmarshal([]byte(on[0].options), &c.Options); err != nil {
			return nil, err
		}
	}
	if all {
		c.Files = []string{}
	}

	// A package that has the check off keeps its folder out of another's scope.
	exempt := map[int][]string{}
	for i, it := range on {
		exempt[i] = it.exempt
		for _, o := range items {
			if o.off && o.folder != it.folder && below(o.folder, it.folder) {
				exempt[i] = append(exempt[i], o.folder+"/**")
			}
		}
	}
	// An exempt glob of one package stays only where it hides no file another package has checked.
	for i, it := range on {
		for _, g := range exempt[i] {
			hides := false
			for j, o := range on {
				nested := o.folder != it.folder && below(o.folder, it.folder) && reaches(g, o.folder)
				if j != i && (o.folder == it.folder || nested) && !slices.Contains(exempt[j], g) {
					hides = true
				}
			}
			if !hides {
				c.Exempt = append(c.Exempt, g)
				continue
			}
			for _, r := range it.rules {
				missed.add(r, "exempt", "the files are checked for another folder's entry", []string{it.folder})
			}
		}
	}
	for _, s := range []*[]string{&c.Rules, &c.Files, &c.Exempt} {
		slices.SortFunc(*s, func(a, b string) int { return bytes.Compare([]byte(a), []byte(b)) })
		*s = slices.Compact(*s)
	}
	return c, nil
}
