package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds included_rules and excluded_rules of the project's own file to the entries, and says which rule the
// built file does not give squawk. It reads the text alone. squawk has one config for a whole run, so an own file is
// held to the entries of every package. In ownName, which the build merges into the built file, a list is the whole
// list, so a list of included rules that lacks an asked one turns it off.

// ask is one squawk rule the entries ask for: the rules that ask and the folders.
type ask struct {
	rules   []string
	folders []string
}

func asks(packages []wire.BuildPackage) map[string]ask {
	out := map[string]ask{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			key := canonical(e.Key)
			if e.Off || key == syntaxError || key == unusedIgnore {
				continue
			}
			a := out[key]
			a.rules = append(a.rules, e.Rules...)
			a.folders = append(a.folders, pkg.Folder)
			out[key] = a
		}
	}
	for key, a := range out {
		slices.Sort(a.rules)
		a.rules = slices.Compact(a.rules)
		// The root takes in every folder.
		if slices.Contains(a.folders, "") {
			a.folders = []string{}
		}
		out[key] = a
	}
	return out
}

// Compare is the call compare.
func (Squawk) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	asked := asks(req.Packages)
	weakened := map[string]bool{}
	for _, f := range req.Own {
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		hold(&out, f.Path, f.Data.Text(), asked, s, weakened)
	}

	reported := map[string]bool{}
	for _, f := range req.Built {
		// The shown file is no config of squawk's.
		if path.Base(f.Path) != builtName {
			continue
		}
		s, err := readConfig([]wire.Config{{Path: f.Path, Data: &f.Data}})
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return out, nil
		}
		for key := range asked {
			reported[key] = s.on(key, slices.Contains(defaultRules, key))
		}
	}
	for _, key := range sortedKeys(asked) {
		if reported[key] || weakened[key] {
			continue
		}
		for _, rule := range asked[key].rules {
			// A rule of two entries that are not given is one row.
			if !slices.ContainsFunc(out.Missing, func(m wire.MissingRule) bool { return m.Rule == rule }) {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: asked[key].folders})
			}
		}
	}
	return out, nil
}

// hold adds to out what one own file's lists are against what is asked. An exclusion wins over an inclusion.
func hold(out *wire.CompareResponse, file, text string, asked map[string]ask, s settings, weakened map[string]bool) {
	for _, key := range sortedKeys(asked) {
		var line int
		var verdict wire.Verdict
		var theirs string
		switch {
		case s.excluded[key]:
			line, verdict, theirs = lineOf(text, "excluded_rules", key), wire.VerdictWeaker, "off"
		case s.included[key]:
			line, verdict, theirs = lineOf(text, "included_rules", key), wire.VerdictCovered, "error"
		case s.writesIncluded && path.Base(file) == ownName && slices.Contains(optInRules, key):
			line, verdict, theirs = lineOf(text, "included_rules", key), wire.VerdictWeaker, "off"
		default:
			continue
		}
		l := wire.CompareLine{File: file, Line: line, EndLine: line, Folders: asked[key].folders, Verdict: verdict, Ours: word("error"), Theirs: word(theirs)}
		if verdict == wire.VerdictWeaker {
			looser := true
			l.Looser, weakened[key] = &looser, true
		}
		for _, rule := range asked[key].rules {
			l.Rule = rule
			out.Lines = append(out.Lines, l)
		}
	}
	for _, key := range sortedKeys(s.included) {
		if _, ok := asked[key]; ok || s.excluded[key] {
			continue
		}
		line := lineOf(text, "included_rules", key)
		out.Lines = append(out.Lines, wire.CompareLine{File: file, Line: line, EndLine: line, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: word("error")})
	}
}

// names are the words a config may write the rule as: its own, another spelling, and a name that stands for it.
func names(rule string) []string {
	out := []string{rule}
	if rule == "prefer-timestamp-tz" {
		out = append(out, "prefer-timestamptz")
	}
	if slices.Contains(aliased, rule) {
		out = append(out, alias)
	}
	return out
}

// lineOf is the line that names the rule in the list, or the list's first line.
func lineOf(text, list, rule string) int {
	at, n := 0, 0
	for l := range strings.Lines(text) {
		n++
		l = strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(l, "#"):
			continue
		case strings.HasPrefix(l, list):
			at = n
		}
		if at != 0 && slices.ContainsFunc(names(rule), func(w string) bool {
			return strings.Contains(l, `"`+w+`"`) || strings.Contains(l, `'`+w+`'`)
		}) {
			return n
		}
	}
	return at
}

// sortedKeys are the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// word is a string as a value of an answer.
func word(v string) wire.Value {
	b, _ := json.Marshal(v)
	return b
}
