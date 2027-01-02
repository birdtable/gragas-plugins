package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare holds each forbidden rule of the project's own JSON config, and of the files it extends, against the entry of
// its name. A rule of the project's config wins over the extended one, attribute by attribute. A JavaScript config is a
// program, which is not read.

// asked is the rules the entries ask for, by name: the root's where it states one.
func asked(packages []wire.BuildPackage) map[string]wanted {
	out := map[string]wanted{}
	sorted := slices.Clone(packages)
	slices.SortStableFunc(sorted, func(a, b wire.BuildPackage) int { return strings.Compare(a.Folder, b.Folder) })
	for _, pkg := range sorted {
		for _, e := range pkg.Entries {
			// An entry build refuses is build's to say.
			r, err := ruleOf(e.PresetEntry, "")
			if err != nil || e.Off {
				continue
			}
			w, seen := out[e.Key]
			if !seen {
				w.rule = r
			}
			w.rules = union(w.rules, e.Rules)
			out[e.Key] = w
		}
	}
	return out
}

// foldersOf is the folders a rule is asked for; none is the whole project.
func foldersOf(packages []wire.BuildPackage, name string) []string {
	out := []string{}
	for _, pkg := range packages {
		if slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == name && !e.Off }) {
			if pkg.Folder == "" {
				return []string{}
			}
			out = union(out, []string{pkg.Folder})
		}
	}
	return out
}

// ownConfig is what compare reads of a project's JSON config.
type ownConfig struct {
	Extends   json.RawMessage              `json:"extends"`
	Forbidden []map[string]json.RawMessage `json:"forbidden"`
	Options   map[string]json.RawMessage   `json:"options"`
}

func readOwn(text string) (ownConfig, []string, error) {
	var c ownConfig
	doc, err := parseJSONC(text)
	if err != nil {
		return c, nil, err
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return c, nil, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, nil, err
	}
	var extends []string
	if plugin.Given(c.Extends) {
		var one string
		if json.Unmarshal(c.Extends, &one) == nil {
			extends = []string{one}
		} else if err := json.Unmarshal(c.Extends, &extends); err != nil {
			return c, nil, fmt.Errorf("extends is no text and no list of texts")
		}
	}
	return c, extends, nil
}

// leavesWhole says whether an option of a project's config leaves every violation as it is: it only says how the run
// reports, it holds its default, or it is a doNotFollow of node_modules alone. An option the built file sets leaves them
// so at that value alone: the project's own wins over the built one, and the tool's default sees less. An option not
// known here does not.
func leavesWhole(name string, value json.RawMessage) bool {
	if _, ok := builtValues[name]; ok {
		return asBuilt(name, value)
	}
	if name != "doNotFollow" {
		return slices.Contains(wholeGraph, name) || atDefault(name, value)
	}
	var object map[string]json.RawMessage
	if json.Unmarshal(value, &object) == nil {
		if len(object) != 1 {
			return false
		}
		value = object["path"]
	}
	var one string
	var list []string
	if json.Unmarshal(value, &one) == nil {
		list = []string{one}
	} else if json.Unmarshal(value, &list) != nil {
		return false
	}
	return len(list) == 1 && (list[0] == "node_modules" || list[0] == "^node_modules")
}

// line is the line that names the rule, or no line.
func line(text, name string) int {
	for i, l := range strings.Split(text, "\n") {
		if strings.Contains(l, `"`+name+`"`) {
			return i + 1
		}
	}
	return 0
}

// compared is how one rule of a project's file stands against the entry's.
func compared(file string, at int, theirs map[string]json.RawMessage, w wanted, folders []string) ([]wire.CompareLine, []wire.Unread) {
	var lines []wire.CompareLine
	var unread []wire.Unread
	add := func(verdict wire.Verdict, ours, its string) {
		a, errA := json.Marshal(ours)
		b, errB := json.Marshal(its)
		if errA != nil || errB != nil {
			return
		}
		for _, r := range w.rules {
			l := wire.CompareLine{File: file, Line: at, EndLine: at, Rule: r, Folders: folders, Verdict: verdict, Ours: a, Theirs: b}
			if verdict == wire.VerdictWeaker || verdict == wire.VerdictStricter {
				looser := verdict == wire.VerdictWeaker
				l.Looser = &looser
			}
			lines = append(lines, l)
		}
	}
	level := w.Severity
	if raw, ok := theirs["severity"]; ok {
		var its string
		switch {
		case json.Unmarshal(raw, &its) != nil:
			unread = append(unread, wire.Unread{File: file, Why: "the severity of " + w.Name + " is no text"})
		case rank[its] < rank[w.Severity]:
			level = its
			add(wire.VerdictWeaker, w.Name+" at "+w.Severity, w.Name+" at "+its)
		case rank[its] > rank[w.Severity]:
			level = its
			add(wire.VerdictStricter, w.Name+" at "+w.Severity, w.Name+" at "+its)
		}
	}
	for _, part := range []struct {
		name string
		ours json.RawMessage
	}{{"from", w.From}, {"to", w.To}} {
		if raw, ok := theirs[part.name]; ok && !same(raw, part.ours) {
			unread = append(unread, wire.Unread{File: file, Why: "the " + part.name + " of " + w.Name + " is not the entry's, and which of the two forbids more is not told"})
		}
	}
	if len(lines) == 0 && len(unread) == 0 {
		add(wire.VerdictCovered, w.Name+" at "+level, w.Name+" at "+level)
	}
	return lines, unread
}

// Compare says how each forbidden rule of the project's files stands against the entry.
func (c Cruiser) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	wants := asked(req.Packages)

	held := map[string]bool{}
	for _, f := range req.Built {
		if path.Base(f.Path) != presetName {
			continue
		}
		if built, _, err := readOwn(f.Data.Text()); err == nil {
			for _, r := range built.Forbidden {
				var name string
				if json.Unmarshal(r["name"], &name) == nil {
					held[name] = true
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(wants)) {
		if !held[name] {
			for _, r := range wants[name].rules {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: foldersOf(req.Packages, name)})
			}
		}
	}

	var visit func(f wire.File, deeper bool)
	visit = func(f wire.File, deeper bool) {
		if !strings.HasSuffix(f.Path, ".json") {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "a JavaScript or TypeScript config is a program, which is not read"})
			return
		}
		cfg, extends, err := readOwn(f.Data.Text())
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return
		}
		for _, name := range extends {
			local := path.Join(path.Dir(f.Path), name)
			if local == builtPath {
				continue
			}
			i := slices.IndexFunc(req.Own, func(o wire.File) bool { return o.Path == local })
			if !deeper || i < 0 || !strings.HasPrefix(name, ".") {
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it extends " + name + ", which is not read"})
				continue
			}
			visit(req.Own[i], false)
		}
		for _, name := range slices.Sorted(maps.Keys(cfg.Options)) {
			if value := cfg.Options[name]; plugin.Given(value) && !leavesWhole(name, value) {
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "options." + name + " can change what a check finds, so whether the rules hold is not told"})
			}
		}
		for _, theirs := range cfg.Forbidden {
			var name string
			_ = json.Unmarshal(theirs["name"], &name)
			w, ok := wants[name]
			if !ok {
				b, err := json.Marshal(name)
				if err == nil {
					at := line(f.Data.Text(), name)
					out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: at, EndLine: at, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: b})
				}
				continue
			}
			lines, unread := compared(f.Path, line(f.Data.Text(), name), theirs, w, foldersOf(req.Packages, name))
			out.Lines, out.Unread = append(out.Lines, lines...), append(out.Unread, unread...)
		}
	}
	if f, _, found := winningConfig(req.Own); found {
		visit(f, true)
	}
	return out, nil
}
