package main

import (
	"bytes"
	"encoding/json"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the rules, include and exclude of the project's own file to the entries, and says which rule the
// built file does not give knip. It reads the text alone. knip has one set of rules for a whole run, so an own file
// is held to the entries of every package.

// ask is one issue type the entries ask for: the strictest severity, the rules and the folders.
type ask struct {
	severity wire.Severity
	rules    []string
	folders  []string
}

func asks(packages []wire.BuildPackage) map[string]ask {
	out := map[string]ask{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off {
				continue
			}
			if e.Trial {
				e.Severity = wire.SeverityWarning // a rule on trial warns
			}
			a := out[e.Key]
			if a.severity != wire.SeverityError {
				a.severity = e.Severity
			}
			a.rules = append(a.rules, e.Rules...)
			a.folders = append(a.folders, pkg.Folder)
			out[e.Key] = a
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
func (Knip) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	asked := asks(req.Packages)
	weakened := map[string]bool{}
	for _, f := range req.Own {
		data, _, err := asksProduction(f.Data.Raw())
		var s settings
		if err == nil {
			s, err = read("/own", f.Path, data)
		}
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		at := places(f.Data.Raw())
		hold(&out, f.Path, asked, s, at, weakened)
		shownLayout(&out, f.Path, f.Data.Raw(), at)
	}

	reported := map[string]bool{}
	for _, f := range req.Built {
		// The shown file is no config of knip's.
		if path.Base(f.Path) != builtName {
			continue
		}
		s, err := read("/built", f.Path, f.Data.Raw())
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			return out, nil
		}
		reported = s.reported(req.ToolVersion)
	}
	for _, key := range sortedKeys(asked) {
		if reported[key] || weakened[key] {
			continue
		}
		for _, rule := range asked[key].rules {
			// A rule of two types that are not given is one row.
			if !slices.ContainsFunc(out.Missing, func(m wire.MissingRule) bool { return m.Rule == rule }) {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: asked[key].folders})
			}
		}
	}
	return out, nil
}

// kinds are the names a list of types turns on or off with key: its own, and dependencies for its two kinds.
func kinds(key string) []string {
	if key == "devDependencies" || key == "optionalPeerDependencies" {
		return []string{key, "dependencies"}
	}
	return []string{key}
}

// hold adds to out what one own file's settings are against what is asked.
func hold(out *wire.CompareResponse, file string, asked map[string]ask, s settings, at map[string]int, weakened map[string]bool) {
	within := func(list []string, key string) bool {
		return slices.ContainsFunc(kinds(key), func(k string) bool { return slices.Contains(list, k) })
	}
	// An include list replaces knip's default set unless it holds the two namespace types alone.
	replaces := slices.ContainsFunc(s.Include, func(t string) bool { return t != "nsExports" && t != "nsTypes" })
	for _, key := range sortedKeys(asked) {
		a := asked[key]
		var where string
		var verdict wire.Verdict
		var theirs string
		off := slices.IndexFunc(kinds(key), func(k string) bool { return s.Rules[k] == "off" })
		switch rule := s.Rules[key]; {
		case off >= 0:
			where, verdict, theirs = "rules."+kinds(key)[off], wire.VerdictWeaker, "off"
		case within(s.Exclude, key):
			where, verdict, theirs = "exclude", wire.VerdictWeaker, "off"
		case replaces && !within(s.Include, key):
			where, verdict, theirs = "include", wire.VerdictWeaker, "off"
		case rule != "":
			where, theirs = "rules."+key, rule
			switch rule {
			case ruleOf[a.severity]:
				verdict = wire.VerdictCovered
			case "warn":
				verdict = wire.VerdictWeaker
			default:
				verdict = wire.VerdictStricter
			}
		case within(s.Include, key):
			where, verdict, theirs = "include", wire.VerdictCovered, ruleOf[a.severity]
		default:
			continue
		}
		l := wire.CompareLine{File: file, Line: at[where], EndLine: at[where], Folders: a.folders, Verdict: verdict, Ours: word(ruleOf[a.severity]), Theirs: word(theirs)}
		if verdict != wire.VerdictCovered {
			looser := verdict == wire.VerdictWeaker
			l.Looser = &looser
			weakened[key] = weakened[key] || looser
		}
		for _, rule := range a.rules {
			l.Rule = rule
			// One line of the file that turns off two types of a rule is one row.
			if !slices.ContainsFunc(out.Lines, func(o wire.CompareLine) bool {
				return o.Rule == rule && o.Line == l.Line && o.Verdict == l.Verdict && string(o.Theirs) == string(l.Theirs)
			}) {
				out.Lines = append(out.Lines, l)
			}
		}
	}
	for _, key := range issueTypes {
		if _, ok := asked[key]; ok {
			continue
		}
		where, theirs := "rules."+key, s.Rules[key]
		if theirs == "" && slices.Contains(offByDefault, key) && slices.Contains(s.Include, key) {
			where, theirs = "include", "error"
		}
		if theirs == "" || theirs == "off" || slices.Contains(s.Exclude, key) {
			continue
		}
		out.Lines = append(out.Lines, wire.CompareLine{File: file, Line: at[where], EndLine: at[where], Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: word(theirs)})
	}
}

// whichFiles are the keys that say which files knip reads. What they leave unread is not judged, so each is shown.
var whichFiles = []string{"entry", "paths", "project", "workspaces"}

// shownLayout adds a line for each of those keys of an own file read has taken: the project's own, and no finding.
func shownLayout(out *wire.CompareResponse, file string, data []byte, at map[string]int) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return
	}
	for _, key := range whichFiles {
		var value bytes.Buffer
		if raw, ok := root[key]; ok && json.Compact(&value, raw) == nil {
			out.Lines = append(out.Lines, wire.CompareLine{File: file, Line: at[key], EndLine: at[key], Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: value.Bytes()})
		}
	}
}

// places is the line of include, of exclude and of each member of rules, in a text read has taken.
func places(data []byte) map[string]int {
	out := map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(data))
	line := func() int { return 1 + bytes.Count(data[:dec.InputOffset()], []byte("\n")) }
	skip := func() {
		var v json.RawMessage
		_ = dec.Decode(&v)
	}
	_, _ = dec.Token()
	for dec.More() {
		key, _ := dec.Token()
		name, _ := key.(string)
		out[name] = line()
		if name != "rules" {
			skip()
			continue
		}
		if t, _ := dec.Token(); t != json.Delim('{') {
			continue
		}
		for dec.More() {
			member, _ := dec.Token()
			m, _ := member.(string)
			out["rules."+m] = line()
			skip()
		}
		_, _ = dec.Token()
	}
	return out
}

// word is a string as a value of an answer.
func word(v string) wire.Value {
	b, _ := json.Marshal(v)
	return b
}
