package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// build writes one rules.yml for every package, which the project's sgconfig.yml names by its folder in ruleDirs. A
// rule is held to the folders that have it by its own files and ignores, which ast-grep counts from sgconfig.yml's
// folder, so the file's own place does not matter. The project's own rules are not merged in: ast-grep reads them from
// their own folders, and compare says what they do to the rulebook's. gragas settles everything before the call.

const (
	// ast-grep reads every .yml and .yaml of a ruleDirs folder, so the second file ends in neither
	shownName  = "shown.rules"
	presetsDir = ".gragas/presets/ast-grep"
)

// decided is the folders of a package a decision is of: the package's own where the decision is of it or of a folder
// above it, and apart from it the folders below it the decision names.
func decided(folders []string, pkg string) (whole bool, below []string) {
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(pkg, f) }) {
		return true, nil
	}
	for _, f := range folders {
		if under(f, pkg) {
			below = append(below, f)
		}
	}
	return false, below
}

// everything is the glob of every file of a folder.
func everything(folder string) string {
	if folder == "" {
		return "**"
	}
	return plain.Replace(folder) + "/**"
}

// inside is a glob of an entry, counted from the root, as it holds in a package's folder: one that names the folder
// first, or one at any depth. It answers false for any other.
func inside(glob, folder string) (string, bool) {
	switch {
	case folder == "" || strings.HasPrefix(glob, folder+"/"):
		return glob, true
	case strings.HasPrefix(glob, "**/"):
		return plain.Replace(folder) + "/" + glob, true
	}
	return "", false
}

// held is one rule of the built file: the entry as it is written, and where it holds.
type held struct {
	entry   wire.BuildEntry
	folders []string
	files   []string
	ignores []string
	parts   []part
}

// part is one package's entry of a rule, with its globs as they are written from the root.
type part struct {
	folder         string
	entry          wire.BuildEntry
	files, exempts []string
}

// reachesInto is whether a glob counted from the root can match a file of a folder.
func reachesInto(glob, folder string) bool {
	text, wild := glob, false
	if i := strings.IndexAny(glob, "*?[{"); i >= 0 {
		text, wild = glob[:i], true
	}
	dir := plain.Replace(folder) + "/"
	return strings.HasPrefix(text, dir) || wild && strings.HasPrefix(dir, text)
}

func (m merger) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}}
	// a rule at report is in no built file, as a rule left out is
	left := slices.Clone(req.LeftOut)
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			left = append(left, wire.RuleLeftOut{Rule: l.Rule, Folders: l.Folders})
		}
	}
	packages, ignores, missed := leaveOut(req.Packages, left)
	out.NotDone = append(out.NotDone, missed...)

	// say names what is not done for each of the rules, once
	said := map[string]bool{}
	say := func(rules []string, what string, folders []string, why string) {
		for _, rule := range rules {
			if id := rule + "\x00" + what + "\x00" + strings.Join(folders, "\x00") + "\x00" + why; !said[id] {
				said[id] = true
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: rule, What: what, Folders: folders, Why: why})
			}
		}
	}
	rules := map[string]*held{}
	var keys []string
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			r, ok := rules[e.Key]
			if !ok {
				r = &held{entry: e, ignores: ignores[e.Key]}
				rules[e.Key] = r
				keys = append(keys, e.Key)
			} else {
				if !sameRule(r.entry, e) {
					say(e.Rules, "entry", []string{pkg.Folder}, "one rules.yml holds one rule of an id, and it is written as the first package with it has it")
				}
				both := slices.Concat(r.entry.Rules, e.Rules)
				slices.Sort(both)
				r.entry.Rules = slices.Compact(both)
			}
			if !slices.Contains(r.folders, pkg.Folder) {
				r.folders = append(r.folders, pkg.Folder)
			}
			one := part{folder: pkg.Folder, entry: e}
			if len(e.Files) == 0 {
				one.files = []string{everything(pkg.Folder)}
			}
			for _, g := range e.Files {
				if in, ok := inside(g, pkg.Folder); ok {
					one.files = append(one.files, in)
					continue
				}
				// held to the whole package, which is wider than asked
				one.files = append(one.files, everything(pkg.Folder))
				say(e.Rules, "files", []string{pkg.Folder}, g+" cannot be held to the package's folder")
			}
			for _, g := range e.Exempt {
				if in, ok := inside(g, pkg.Folder); ok {
					one.exempts = append(one.exempts, in)
					continue
				}
				say(e.Rules, "exempt", []string{pkg.Folder}, g+" cannot be held to the package's folder")
			}
			r.parts = append(r.parts, one)
		}
	}
	// the deepest package with a rule decides for its files, and one rule has one list of files and one of ignores
	for _, key := range keys {
		r := rules[key]
		for _, above := range r.parts {
			var below []part
			for _, p := range r.parts {
				if p.folder != above.folder && under(p.folder, above.folder) {
					below = append(below, p)
				}
			}
			r.files = append(r.files, above.files...)
			for _, p := range below {
				wider := func(g string) bool {
					return reachesInto(g, p.folder) && !slices.ContainsFunc(above.entry.Files, func(f string) bool { return slices.Contains(p.entry.Files, f) && strings.HasSuffix(g, f) })
				}
				if len(p.entry.Files) > 0 && slices.ContainsFunc(above.files, wider) {
					say(p.entry.Rules, "files", []string{p.folder}, "the entry of a folder above names files of this one that its own entry does not, and one rule has one list of files")
				}
			}
			// two entries of one folder: the one rule has the files of both and the exemptions both have
			if len(above.entry.Files) > 0 && slices.ContainsFunc(r.parts, func(p part) bool {
				return p.folder == above.folder && slices.ContainsFunc(p.files, func(g string) bool { return !slices.Contains(above.files, g) })
			}) {
				say(above.entry.Rules, "files", []string{above.folder}, "another entry of this folder has wider files, and one rule has one list of files")
			}
			for _, g := range above.exempts {
				if slices.ContainsFunc(r.parts, func(p part) bool { return p.folder == above.folder && !slices.Contains(p.exempts, g) }) {
					say(above.entry.Rules, "exempt", []string{above.folder}, g+" would take the files of another entry of this folder, which does not exempt them")
					continue
				}
				takes := slices.ContainsFunc(below, func(p part) bool {
					return reachesInto(g, p.folder) && !slices.ContainsFunc(p.entry.Exempt, func(x string) bool { return strings.HasSuffix(g, x) })
				})
				if takes {
					say(above.entry.Rules, "exempt", []string{above.folder}, g+" would take files of a folder below, whose own entry does not exempt them")
					continue
				}
				r.ignores = append(r.ignores, g)
			}
		}
	}
	// where the entries of an id differ in level, the rule is written at the stricter one
	for _, key := range keys {
		r := rules[key]
		for _, p := range r.parts {
			if strictness(p.entry.Severity) > strictness(r.entry.Severity) {
				r.entry.Severity = p.entry.Severity
			}
		}
		for _, p := range r.parts {
			if strictness(p.entry.Severity) < strictness(r.entry.Severity) {
				say(p.entry.Rules, "entry", []string{p.folder}, "one rules.yml holds one rule of an id, and it is written at the stricter level")
			}
		}
	}
	// a package that lacks a rule is not held to it by the package above it
	for _, key := range keys {
		r := rules[key]
		for _, pkg := range req.Packages {
			above := slices.ContainsFunc(r.folders, func(f string) bool { return f != pkg.Folder && under(pkg.Folder, f) })
			has := slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == key })
			switch {
			case !above || has:
			case slices.ContainsFunc(r.folders, func(f string) bool { return f != pkg.Folder && under(f, pkg.Folder) }):
				say(r.entry.Rules, "left-out", []string{pkg.Folder}, "a folder below has the rule, and an ignore of this folder would take it from there too")
			default:
				r.ignores = append(r.ignores, everything(pkg.Folder))
			}
		}
	}

	for _, c := range req.Changed {
		if !slices.ContainsFunc(req.Packages, func(pkg wire.BuildPackage) bool {
			return slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool {
				return e.Key == c.Key && e.Target == c.Target && slices.Contains(e.Rules, c.Rule)
			})
		}) {
			say([]string{c.Rule}, "change-folder", append([]string{}, c.Folders...), "no entry of "+c.Key+" holds the rule")
		}
	}

	for _, key := range keys {
		r := rules[key]
		for _, c := range req.Changed {
			// a change is for one rule: where the id does not hold it, or it is left out, the id keeps its value
			if c.Key != key || c.Target != r.entry.Target || !slices.Contains(r.entry.Rules, c.Rule) || gone(c.Rule, r.parts, left) {
				continue
			}
			whole, part := reaches(c.Folders, r.folders)
			if whole {
				r.entry.Value = c.Value
				for _, rule := range r.entry.Rules {
					asked := slices.ContainsFunc(req.Changed, func(o wire.RuleChange) bool {
						here, _ := reaches(o.Folders, r.folders)
						return o.Rule == rule && o.Key == key && o.Target == c.Target && string(o.Value) == string(c.Value) && here
					})
					if !asked && !gone(rule, r.parts, left) {
						say([]string{rule}, "change", r.folders, "one rules.yml holds one rule of an id, so the change for "+c.Rule+" holds for this rule too")
					}
				}
			} else if len(part) > 0 {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: c.Rule, What: "change-folder", Folders: part, Why: "one rules.yml holds one rule of an id"})
			}
		}
		var warned []string
		for _, l := range req.Level {
			if l.Level != wire.SetWarn || !slices.Contains(r.entry.Rules, l.Rule) {
				continue
			}
			whole, part := reaches(l.Folders, r.folders)
			if whole {
				warned = append(warned, l.Rule)
			} else if len(part) > 0 {
				out.NotDone = append(out.NotDone, wire.NotDone{Rule: l.Rule, What: "level-warn", Folders: part, Why: "one rules.yml holds one rule of an id"})
			}
		}
		// an entry has one level: it goes to warning where every rule of it does
		others := slices.DeleteFunc(slices.Clone(r.entry.Rules), func(rule string) bool {
			return slices.Contains(warned, rule) || gone(rule, r.parts, left)
		})
		switch {
		case len(warned) == 0 || r.entry.Severity == wire.SeverityWarning:
		case len(others) == 0:
			r.entry.Severity = wire.SeverityWarning
		default:
			say(warned, "level-warn", r.folders, "its entry also carries "+strings.Join(others, ", ")+", which stays at error")
		}
	}

	entries := []wire.BuildEntry{}
	for _, key := range keys {
		entries = append(entries, rules[key].entry)
	}
	head, docs, missed, err := m.documents(req.ToolVersion, req.Mark, entries)
	if err != nil {
		if at := m.refusedAsSent(req, req.Packages); at != nil {
			return wire.BuildResponse{}, at
		}
		return wire.BuildResponse{}, err
	}
	if err := m.refusedAsSent(req, unwritten(req.Packages, entries)); err != nil {
		return wire.BuildResponse{}, err
	}
	out.NotDone = append(out.NotDone, missed...)
	text, own, err := narrowed(head, docs, rules)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	for _, id := range own {
		say(rules[id].entry.Rules, "files", rules[id].folders, "the rule's document has its own files, which this plugin does not narrow")
	}
	out.Files = append(out.Files, wire.BuiltFile{Path: rulesFile, Text: text, Role: wire.RoleBuilt})
	out.Lines = append(out.Lines, wire.AddLine{Folder: "", File: "sgconfig.yml", At: "/ruleDirs", Form: "list", Target: presetsDir})

	shown, unshown, err := m.shownText(req)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	if shown != "" {
		out.Files = append(out.Files, wire.BuiltFile{Path: shownName, Text: shown, Role: wire.RoleShown})
	}
	out.NotDone = append(out.NotDone, ofShown(req, out.NotDone, unshown)...)
	return out, nil
}

// shownText is the second file: a rule file of the rules at report and of the values that wait, and no other rule, as
// the build writes it, with what that build could not do. The project's own rules are no part of it. "" is none.
func (m merger) shownText(req wire.BuildRequest) (string, []wire.NotDone, error) {
	second := req
	second.Level, second.Shown, second.Own = nil, nil, nil
	// A value that waits is read as a change, after the changes in effect, so it is the one that holds.
	second.Changed = slices.Concat(req.Changed, req.Shown)
	second.Packages = nil
	held := false
	for _, pkg := range req.Packages {
		var entries []wire.BuildEntry
		for _, e := range pkg.Entries {
			var rules []string
			for _, rule := range e.Rules {
				if slices.ContainsFunc(req.Level, func(d wire.RuleLevel) bool {
					return d.Level == wire.SetReport && d.Rule == rule && meets(d.Folders, pkg.Folder)
				}) {
					rules = append(rules, rule)
				}
			}
			for _, c := range req.Shown {
				if c.Key == e.Key && c.Target == e.Target && slices.Contains(e.Rules, c.Rule) && meets(c.Folders, pkg.Folder) {
					rules = append(rules, c.Rule)
				}
			}
			if len(rules) > 0 {
				slices.Sort(rules)
				e.Rules = slices.Compact(rules)
				entries = append(entries, e)
				held = true
			}
		}
		// a package with nothing left stays one, so that a rule above it is still held apart from its folder
		pkg.Entries = entries
		second.Packages = append(second.Packages, pkg)
	}
	if !held {
		return "", nil, nil
	}
	built, err := m.Build(second)
	if err != nil {
		return "", nil, err
	}
	return built.Files[0].Text, built.NotDone, nil
}

// ofShown is what the second build could not do for a rule at report or a value that waits, less what said holds
// already. It is said of the second file alone, never of the built one.
func ofShown(req wire.BuildRequest, said, second []wire.NotDone) []wire.NotDone {
	var out []wire.NotDone
	for _, n := range second {
		asked := slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return l.Level == wire.SetReport && l.Rule == n.Rule }) ||
			slices.ContainsFunc(req.Shown, func(c wire.RuleChange) bool { return c.Rule == n.Rule })
		if asked && !slices.ContainsFunc(said, func(o wire.NotDone) bool {
			return o.Rule == n.Rule && o.Why == n.Why && slices.Equal(o.Folders, n.Folders)
		}) {
			n.What = "level-report"
			out = append(out, n)
		}
	}
	return out
}

// meets is whether a decision for folders reaches into folder: none named is everywhere.
func meets(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) || under(f, folder) })
}

// refusedAsSent is the refusal of the first package whose entries the SDK does not take, pointing at the entry where it
// stands in the request. packages are req's, each with all of its entries or with some: an entry is refused for what it
// holds alone, so the whole package is written again only to say where.
func (m merger) refusedAsSent(req wire.BuildRequest, packages []wire.BuildPackage) error {
	for i, pkg := range packages {
		if len(pkg.Entries) == 0 {
			continue
		}
		if _, err := m.written(req.ToolVersion, req.Mark, pkg.Entries); err != nil {
			if _, whole := m.written(req.ToolVersion, req.Mark, req.Packages[i].Entries); whole != nil {
				err = whole
			}
			return ofPackage(i, err)
		}
	}
	return nil
}

// unwritten is each package with the entries that were not written as they were sent: those left out or at report, and
// those that differ from the one written under their id.
func unwritten(packages []wire.BuildPackage, written []wire.BuildEntry) []wire.BuildPackage {
	byKey := map[string]wire.BuildEntry{}
	for _, e := range written {
		byKey[e.Key] = e
	}
	out := make([]wire.BuildPackage, len(packages))
	for i, pkg := range packages {
		for _, e := range pkg.Entries {
			w, ok := byKey[e.Key]
			if !ok || e.Target != w.Target || e.Severity != w.Severity || e.Off != w.Off || !bytes.Equal(e.Value, w.Value) || !bytes.Equal(e.Options, w.Options) {
				out[i].Entries = append(out[i].Entries, e)
			}
		}
	}
	return out
}

// written is the SDK's build of entries as one package at the root, which writes rules.yml. Where an entry holds is
// put on its rule afterwards (narrowed).
func (m merger) written(toolVersion, mark string, entries []wire.BuildEntry) (wire.BuildResponse, error) {
	whole := []wire.BuildEntry{}
	for _, e := range entries {
		whole = append(whole, wire.BuildEntry{PresetEntry: e.PresetEntry})
	}
	return m.Plugin.Build(wire.BuildRequest{ToolVersion: toolVersion, Mark: mark, Packages: []wire.BuildPackage{{Entries: whole}}})
}

// gone is whether a rule is left out, or at report, in every package whose entry has it.
func gone(rule string, parts []part, left []wire.RuleLeftOut) bool {
	return !slices.ContainsFunc(parts, func(p part) bool {
		return slices.Contains(p.entry.Rules, rule) && !slices.ContainsFunc(left, func(d wire.RuleLeftOut) bool {
			whole, _ := decided(d.Folders, p.folder)
			return d.Rule == rule && whole
		})
	})
}

// strictness orders the levels of an entry; one that states none fails as an error.
func strictness(s wire.Severity) int {
	switch s {
	case wire.SeverityError, "":
		return 2
	case wire.SeverityWarning:
		return 1
	}
	return 0
}

// sameRule is whether two entries write the same rule document, their level aside. The rules that hold an entry are
// not written.
func sameRule(a, b wire.BuildEntry) bool {
	a.Rules, b.Rules = nil, nil
	a.Severity, b.Severity = "", ""
	x, _ := json.Marshal(a.PresetEntry)
	y, _ := json.Marshal(b.PresetEntry)
	return string(x) == string(y)
}

// reaches is whether a decision is of every folder that has the rule, and else the folders it is of.
func reaches(decision, folders []string) (whole bool, part []string) {
	whole = true
	for _, f := range folders {
		all, below := decided(decision, f)
		if all {
			part = append(part, f)
		} else {
			whole = false
			part = append(part, below...)
		}
	}
	return whole, part
}

// narrowed is the text of the built file, its mark line and each rule's document, with each rule's files and ignores on
// its document, and the ids of the rules whose document has its own files, which stand as they are. Ignores add up, so
// a document's own are kept beside them.
func narrowed(head string, docs []json.RawMessage, rules map[string]*held) (string, []string, error) {
	var kept []string
	var b strings.Builder
	b.WriteString(head)
	for i, raw := range docs {
		if i > 0 {
			b.WriteString("---\n")
		}
		var members map[string]json.RawMessage
		if err := json.Unmarshal(raw, &members); err != nil {
			return "", nil, err
		}
		var id string
		if err := json.Unmarshal(members["id"], &id); err != nil {
			return "", nil, errors.New("a written rule has no id")
		}
		r := rules[id]
		if r == nil {
			return "", nil, fmt.Errorf("a written rule has the id %s, which no entry has", strconv.Quote(id))
		}
		files := r.files
		if slices.Contains(files, "**") {
			files = nil
		}
		changedRule := false
		for name, globs := range map[string][]string{"files": files, "ignores": r.ignores} {
			if len(globs) == 0 {
				continue
			}
			// a glob of the document's own is a string or an object (caseInsensitive), and stands as it is
			var all []any
			if own, has := members[name]; has {
				if name == "files" {
					kept = append(kept, id)
					continue
				}
				if err := json.Unmarshal(own, &all); err != nil {
					return "", nil, err
				}
			}
			slices.Sort(globs)
			for _, g := range slices.Compact(globs) {
				if !slices.Contains(all, any(g)) {
					all = append(all, g)
				}
			}
			v, err := json.Marshal(all)
			if err != nil {
				return "", nil, err
			}
			members[name], changedRule = v, true
		}
		if changedRule {
			var err error
			if raw, err = json.Marshal(members); err != nil {
				return "", nil, err
			}
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	return b.String(), kept, nil
}

// ofPackage moves a refusal of one package's entries to where they stand in the request.
func ofPackage(i int, err error) error {
	var refused *wire.Error
	if !errors.As(err, &refused) {
		return err
	}
	at, ok := strings.CutPrefix(refused.Path, "/packages/0/")
	if !ok {
		return err
	}
	moved := *refused
	moved.Path = "/packages/" + strconv.Itoa(i) + "/" + at
	return &moved
}
