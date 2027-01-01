package main

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds each line of the project's own severity levels file to the entries the built file is written from. It
// reads the text alone.

// asked is what the entries ask of one rule of oasdiff's.
type asked struct {
	level   string // none, info, warn or err
	rules   []string
	folders []string
	// byDefault is true of a check no entry names, which the entry defaultsKey holds at its default.
	byDefault bool
}

// rank orders the levels by what they report: info and none report nothing that fails.
var rank = map[string]int{levelNone: 0, "info": 0, levelWarn: 1, levelErr: 2}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }

// asks is the level each entry asks, by rule. Where two differ, the stricter holds.
func asks(packages []wire.BuildPackage) map[string]*asked {
	out := map[string]*asked{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Target != target {
				continue
			}
			level := levelErr
			switch {
			case e.Off:
				level = levelNone
			case e.Trial || e.Severity == wire.SeverityWarning:
				level = levelWarn
			}
			a := out[e.Key]
			if a == nil {
				a = &asked{level: level}
				out[e.Key] = a
			}
			if rank[level] > rank[a.level] {
				a.level = level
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
	return withDefaults(out, packages)
}

// Compare is the call compare.
func (Oasdiff) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	held := asks(req.Packages)
	weakened := map[string]bool{}
	for _, f := range req.Own {
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		for _, key := range sortedKeys(s.levels) {
			if hold(&out, f.Path, lineOf(s.text, key), key, held[key], s.levels[key]) {
				weakened[key] = true
			}
		}
	}

	given := map[string]string{}
	for _, f := range req.Built {
		// The shown file is no config of oasdiff's.
		if path.Base(f.Path) != builtName {
			continue
		}
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return out, nil
		}
		given = s.levels
	}
	for _, key := range sortedKeys(held) {
		a := held[key]
		if rank[a.level] == 0 || rank[given[key]] > 0 || weakened[key] || a.byDefault && showsDefaults(given) {
			continue
		}
		for _, rule := range a.rules {
			m := wire.MissingRule{Rule: rule, Folders: a.folders}
			// The defaults are many checks and one entry: its rule is missing once.
			if !a.byDefault || !slices.ContainsFunc(out.Missing, func(had wire.MissingRule) bool { return had.Rule == rule }) {
				out.Missing = append(out.Missing, m)
			}
		}
	}
	return out, nil
}

// hold adds to out how one line of an own file stands against the entries, and says whether it is weaker.
func hold(out *wire.CompareResponse, file string, line int, check string, a *asked, level string) bool {
	theirs, _ := json.Marshal(level)
	l := wire.CompareLine{File: file, Line: line, EndLine: line, Folders: []string{}, Theirs: theirs, Verdict: wire.VerdictExtra}
	if a == nil {
		out.Lines = append(out.Lines, l)
		return false
	}
	l.Folders = a.folders
	l.Ours, _ = json.Marshal(a.level)
	// A default's line stands for the entry's rule, which does not say the check, so each value does.
	if a.byDefault {
		l.Ours, _ = json.Marshal(map[string]string{check: a.level})
		l.Theirs, _ = json.Marshal(map[string]string{check: level})
	}
	if d := rank[level] - rank[a.level]; d == 0 {
		l.Verdict = wire.VerdictCovered
	} else {
		looser := d < 0
		l.Looser, l.Verdict = &looser, wire.VerdictStricter
		if looser {
			l.Verdict = wire.VerdictWeaker
		}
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

// lineOf is the line that names the rule, or 1.
func lineOf(text, rule string) int {
	n := 0
	for l := range strings.Lines(text) {
		n++
		if f := strings.Fields(l); len(f) > 0 && f[0] == rule {
			return n
		}
	}
	return 1
}
