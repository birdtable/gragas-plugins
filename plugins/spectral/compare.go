package main

import (
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ownNames are the rulesets compare takes of the project's, the first that is there.
var ownNames = []string{
	".spectral.yaml", ".spectral.yml", ".spectral.json", ".spectral.js", ".spectral.mjs",
	"spectral.yaml", "spectral.yml", "spectral.json", "spectral.js", "spectral.mjs",
}

// entriesByKey is the entries by key, the root's where it states one, each with every rule that needs it.
func entriesByKey(packages []wire.BuildPackage) map[string]wire.PresetEntry {
	out := map[string]wire.PresetEntry{}
	sorted := slices.Clone(packages)
	slices.SortStableFunc(sorted, func(a, b wire.BuildPackage) int { return strings.Compare(a.Folder, b.Folder) })
	for _, pkg := range sorted {
		for _, e := range pkg.Entries {
			w, seen := out[e.Key]
			if !seen {
				w = e.PresetEntry
				w.Rules = nil
			}
			w.Rules = append(w.Rules, e.Rules...)
			slices.Sort(w.Rules)
			w.Rules = slices.Compact(w.Rules)
			out[e.Key] = w
		}
	}
	return out
}

// foldersOf is the folders a key is asked on in; none is the whole project.
func foldersOf(packages []wire.BuildPackage, key string) []string {
	out := []string{}
	for _, pkg := range packages {
		if slices.ContainsFunc(pkg.Entries, func(e wire.BuildEntry) bool { return e.Key == key && !e.Off }) {
			if pkg.Folder == "" {
				return []string{}
			}
			out = append(out, pkg.Folder)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// setByName is the rules a ruleset sets itself, under its rules.
func setByName(name, text string) []string {
	read := readYAML
	if strings.HasSuffix(name, ".json") {
		read = readJSON
	}
	doc, err := read(text)
	if err != nil {
		return nil
	}
	rules, _ := doc["rules"].(map[string]any)
	return slices.Sorted(maps.Keys(rules))
}

// line is the line that names the rule, or no line.
func line(text, name string) int {
	for i, l := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimLeft(l, " \t{,"), name+":") || strings.Contains(l, `"`+name+`"`) {
			return i + 1
		}
	}
	return 0
}

// compareRank orders the severities as compare holds them.
var compareRank = map[string]int{"off": 0, "info": 1, "warn": 2, "error": 3}

// Compare holds each rule the project's own ruleset sets against the entry of its name, at the severity the ruleset
// leaves it with. A ruleset in JavaScript is a program, which is not read.
func (Spectral) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	wants := entriesByKey(req.Packages)

	built := map[string]rule{}
	for _, f := range req.Built {
		if path.Base(f.Path) != builtName {
			continue
		}
		if rules, err := parse(f.Data.Text()); err == nil {
			built = rules
		}
	}
	for _, key := range slices.Sorted(maps.Keys(wants)) {
		if _, reported := always[key]; reported || wants[key].Off || built[key].on {
			continue
		}
		for _, r := range wants[key].Rules {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: foldersOf(req.Packages, key)})
		}
	}

	var own wire.File
	for _, name := range ownNames {
		if i := slices.IndexFunc(req.Own, func(f wire.File) bool { return f.Path == name }); i >= 0 {
			own = req.Own[i]
			break
		}
	}
	switch {
	case own.Path == "":
		return out, nil
	case strings.HasSuffix(own.Path, "js"):
		out.Unread = append(out.Unread, wire.Unread{File: own.Path, Why: "a JavaScript ruleset is a program, which is not read"})
		return out, nil
	}
	rules, err := parse(own.Data.Text())
	if err != nil {
		out.Unread = append(out.Unread, wire.Unread{File: own.Path, Why: err.Error()})
		return out, nil
	}
	for _, key := range setByName(own.Path, own.Data.Text()) {
		have, at := rules[key], line(own.Data.Text(), key)
		want, ok := wants[key]
		if !ok {
			theirs, err := json.Marshal(key)
			if err == nil && have.on {
				out.Lines = append(out.Lines, wire.CompareLine{File: own.Path, Line: at, EndLine: at, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: theirs})
			}
			continue
		}
		ours, theirs := "off", "off"
		if !want.Off {
			ours = severityNames[want.Severity]
		}
		if have.on {
			theirs = severityNames[wireSeverity(have.severity)]
		}
		if have.on && have.value != nil && given(want.Value) && !sameDefinition(have.value, want.Value) {
			out.Unread = append(out.Unread, wire.Unread{File: own.Path, Why: "the definition of " + key + " is not the entry's, and which of the two forbids more is not told"})
			continue
		}
		a, errA := json.Marshal(ours)
		b, errB := json.Marshal(theirs)
		if errA != nil || errB != nil {
			continue
		}
		for _, r := range want.Rules {
			l := wire.CompareLine{File: own.Path, Line: at, EndLine: at, Rule: r, Folders: foldersOf(req.Packages, key), Verdict: wire.VerdictCovered, Ours: a, Theirs: b}
			if compareRank[theirs] != compareRank[ours] {
				looser := compareRank[theirs] < compareRank[ours]
				l.Verdict, l.Looser = wire.VerdictStricter, &looser
				if looser {
					l.Verdict = wire.VerdictWeaker
				}
			}
			out.Lines = append(out.Lines, l)
		}
	}
	return out, nil
}

func sameDefinition(def map[string]any, want wire.Value) bool {
	v, err := value(def)
	var a, b any
	return err == nil && json.Unmarshal(v, &a) == nil && json.Unmarshal(want, &b) == nil && reflect.DeepEqual(a, b)
}
