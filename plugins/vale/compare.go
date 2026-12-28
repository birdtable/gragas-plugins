package main

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds each rule line of the project's own config to the entries the built file is written from. It reads the
// config's text alone, and no style: a rule the config turns on by BasedOnStyles has no line.

// asked is what the entries ask of one rule of Vale's.
type asked struct {
	line    string // NO, warning or error
	rules   []string
	folders []string
}

// asks is the line each entry asks, by rule. Where two differ, the stricter holds.
func asks(packages []wire.BuildPackage) map[string]*asked {
	rank := map[string]int{lineOff: 0, lineWarning: 1, lineError: 2}
	out := map[string]*asked{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Target != "prose" {
				continue
			}
			line := lineError
			switch {
			case e.Off:
				line = lineOff
			case e.Trial || e.Severity == wire.SeverityWarning:
				line = lineWarning
			}
			a := out[e.Key]
			if a == nil {
				a = &asked{line: line}
				out[e.Key] = a
			}
			if rank[line] > rank[a.line] {
				a.line = line
			}
			a.rules = append(a.rules, e.Rules...)
			a.folders = append(a.folders, pkg.Folder)
		}
	}
	for _, a := range out {
		slices.Sort(a.rules)
		slices.Sort(a.folders)
		a.rules, a.folders = slices.Compact(a.rules), slices.Compact(a.folders)
	}
	return out
}

// theirs is a rule's line as the config has it.
func (c check) theirs() string {
	switch {
	case !c.on:
		return lineOff
	case c.level == "":
		return "YES"
	}
	return c.level
}

// Compare is the call compare.
func (Vale) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	held := asks(req.Packages)
	weakened := map[string]bool{}
	for _, f := range req.Own {
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(s.checks)) {
			if hold(&out, f.Path, lineOf(f.Data.Text(), key), held[key], s.checks[key]) {
				weakened[key] = true
			}
		}
	}

	given := map[string]check{}
	for _, f := range req.Built {
		// The shown file is no config of Vale's.
		if path.Base(f.Path) != builtName {
			continue
		}
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return out, nil
		}
		given = s.checks
	}
	for _, key := range slices.Sorted(maps.Keys(held)) {
		a := held[key]
		if a.line == lineOff || given[key].on || weakened[key] {
			continue
		}
		for _, rule := range a.rules {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: a.folders})
		}
	}
	return out, nil
}

// hold adds to out how one line of an own config stands against the entries, and says whether it is weaker.
func hold(out *wire.CompareResponse, file string, line int, a *asked, c check) bool {
	theirs, _ := json.Marshal(c.theirs())
	l := wire.CompareLine{File: file, Line: line, EndLine: line, Folders: []string{}, Theirs: theirs, Verdict: wire.VerdictExtra}
	if a == nil {
		out.Lines = append(out.Lines, l)
		return false
	}
	l.Folders = a.folders
	l.Ours, _ = json.Marshal(a.line)
	looser := func(is bool, v wire.Verdict) { l.Looser, l.Verdict = &is, v }
	switch {
	case a.line == c.theirs():
		l.Verdict = wire.VerdictCovered
	case a.line == lineOff:
		looser(false, wire.VerdictStricter)
	case !c.on || a.line == lineError && c.level != "" && c.level != lineError:
		looser(true, wire.VerdictWeaker)
	case a.line == lineWarning && c.level == lineError:
		looser(false, wire.VerdictStricter)
	case a.line == lineWarning && c.level == "suggestion":
		looser(true, wire.VerdictWeaker)
	default:
		// The level a YES gives is the style's, which is not read.
		l.Verdict = wire.VerdictWeaker
	}
	if len(a.rules) == 0 {
		out.Lines = append(out.Lines, l)
	}
	for _, rule := range a.rules {
		l.Rule = rule
		out.Lines = append(out.Lines, l)
	}
	return l.Verdict == wire.VerdictWeaker
}

// lineOf is the line that sets the key, or 1.
func lineOf(text, key string) int {
	n := 0
	for l := range strings.Lines(text) {
		n++
		if name, _, ok := strings.Cut(l, "="); ok && strings.TrimSpace(name) == key {
			return n
		}
	}
	return 1
}
