package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare finds, in the project's own file and in the built one, each line that takes instances out of a status code
// the entries ask for or ranks it lower. It reads the text alone. syncpack runs once over the whole workspace, so a
// file is held to the entries of every package.

// ask is one status code the entries ask for: the strictest severity, the rules and the folders.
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

// weak is one line of a file that weakens a code: its place in the text, and what it says.
type weak struct {
	code, at string
	theirs   string
}

// Compare is the call compare.
func (Syncpack) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	asked := asks(req.Packages)
	named := map[string]bool{}
	for _, f := range req.Own {
		found, root := weakens(f.Data.Raw(), asked)
		if _, err := read("/own", f.Path, f.Data.Raw()); err != nil && len(found) == 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		at := places(f.Data.Raw())
		for _, w := range found {
			a := asked[w.code]
			looser := true
			for _, rule := range a.rules {
				named[rule] = true
				l := wire.CompareLine{File: f.Path, Line: at[w.at], EndLine: at[w.at], Rule: rule, Folders: a.folders,
					Verdict: wire.VerdictWeaker, Ours: word(string(a.severity)), Theirs: word(w.theirs), Looser: &looser}
				// One line that weakens two codes of a rule is one row.
				if !slices.ContainsFunc(out.Lines, func(o wire.CompareLine) bool {
					return o.File == l.File && o.Rule == rule && o.Line == l.Line && string(o.Theirs) == string(l.Theirs)
				}) {
					out.Lines = append(out.Lines, l)
				}
			}
		}
		// What source leaves unread is not judged, so it is shown; a pattern that is weaker has its own row.
		var value bytes.Buffer
		if raw, ok := root["source"]; ok && !slices.ContainsFunc(found, func(w weak) bool { return w.at == "source" }) && json.Compact(&value, raw) == nil {
			out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: at["source"], EndLine: at["source"], Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: value.Bytes()})
		}
	}

	for _, f := range req.Built {
		// The shown file is no config of syncpack's.
		if path.Base(f.Path) != presetName {
			continue
		}
		found, _ := weakens(f.Data.Raw(), asked)
		if _, err := read("/built", f.Path, f.Data.Raw()); err != nil && len(found) == 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		for _, w := range found {
			for _, rule := range asked[w.code].rules {
				// What the project's own file says is named there.
				if !named[rule] {
					named[rule] = true
					out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: asked[w.code].folders})
				}
			}
		}
	}
	return out, nil
}

// weakens is each line of a config that weakens an asked code, and the config's members.
func weakens(data []byte, asked map[string]ask) ([]weak, map[string]json.RawMessage) {
	var root map[string]json.RawMessage
	if json.Unmarshal(data, &root) != nil {
		return nil, nil
	}
	var out []weak
	add := func(code, at, theirs string) { out = append(out, weak{code, at, theirs}) }
	keys := slices.Sorted(maps.Keys(asked))
	var strict bool
	if raw, ok := root["strict"]; ok && json.Unmarshal(raw, &strict) == nil && !strict {
		for _, code := range keys {
			if slices.Contains(suspects, code) && asked[code].severity == wire.SeverityError {
				add(code, "strict", "strict false")
			}
		}
	}
	var sources []string
	if json.Unmarshal(root["source"], &sources) == nil {
		for _, p := range sources {
			if strings.HasPrefix(p, "!") || outside(p) {
				for _, code := range keys {
					add(code, "source", "source "+p)
				}
			}
		}
	}
	for _, group := range []string{"versionGroups", "semverGroups"} {
		list, _ := groups(group, root[group])
		for i, g := range list {
			for _, key := range slices.Sorted(maps.Keys(g)) {
				at := fmt.Sprintf("%s.%d.%s", group, i, key)
				v := strings.TrimSpace(string(g[key]))
				for _, code := range keys {
					// A semver group bears on the codes about a range and on no other.
					if group == "semverGroups" && !strings.Contains(code, "Range") {
						continue
					}
					switch {
					case (key == "isIgnored" || key == "isDisabled") && v != "false":
						add(code, at, key+" "+v)
					case group == "semverGroups":
					case key == "snapTo" || key != "dependencies" && slices.Contains(selectors, key):
						add(code, at, key)
					case key == "policy" && v != `"catalog"`:
						add(code, at, "policy "+strings.Trim(v, `"`))
					case key == "severity":
						var severities map[string]string
						if json.Unmarshal(g[key], &severities) != nil {
							continue
						}
						if s := severities[code]; s != "" && s != "error" && s != "fix" && asked[code].severity == wire.SeverityError {
							add(code, at+"."+code, s)
						}
					}
				}
			}
		}
	}
	return out, root
}

// places is the line of each member of a JSON text, named by its way from the root.
func places(data []byte) map[string]int {
	out := map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(data))
	var walk func(at string)
	walk = func(at string) {
		t, err := dec.Token()
		if err != nil {
			return
		}
		open, ok := t.(json.Delim)
		if !ok {
			return
		}
		for i := 0; dec.More(); i++ {
			name := fmt.Sprint(i)
			if open == '{' {
				key, _ := dec.Token()
				name, _ = key.(string)
			}
			if at != "" {
				name = at + "." + name
			}
			out[name] = 1 + bytes.Count(data[:dec.InputOffset()], []byte("\n"))
			walk(name)
		}
		_, _ = dec.Token()
	}
	walk("")
	return out
}

// word is a string as a value of an answer.
func word(v string) wire.Value {
	b, _ := json.Marshal(v)
	return b
}
