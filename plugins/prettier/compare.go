package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare finds, in the project's own file and in the built one, each option that leaves something unlooked at. Every
// other served option is the project's choice of how code is written. It reads the text alone.

// unlooked are the options that leave something unlooked at, by the value that does.
var unlooked = []struct{ key, value string }{{"embeddedLanguageFormatting", "off"}, {"endOfLine", "auto"}}

// weak is one such line: its place in the text, and what it says.
type weak struct{ at, theirs string }

func weakens(data []byte) []weak {
	var root map[string]any
	if json.Unmarshal(data, &root) != nil {
		return nil
	}
	var out []weak
	look := func(at string, options map[string]any) {
		for _, u := range unlooked {
			if options[u.key] == u.value {
				out = append(out, weak{at + u.key, u.key + " " + u.value})
			}
		}
	}
	look("", root)
	list, _ := root["overrides"].([]any)
	for i, e := range list {
		m, _ := e.(map[string]any)
		options, _ := m["options"].(map[string]any)
		look(fmt.Sprintf("overrides.%d.options.", i), options)
	}
	return out
}

// ask is what the entries ask for, over every package: the rules and the folders, and whether a run fails on it.
func ask(packages []wire.BuildPackage) (rules, folders []string, severity wire.Severity) {
	folders = []string{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off {
				continue
			}
			if e.Trial {
				e.Severity = wire.SeverityWarning // a rule on trial warns
			}
			if severity != wire.SeverityError {
				severity = e.Severity
			}
			rules = append(rules, e.Rules...)
			folders = append(folders, pkg.Folder)
		}
	}
	slices.Sort(rules)
	// The root takes in every folder.
	if slices.Contains(folders, "") {
		folders = []string{}
	}
	return slices.Compact(rules), folders, severity
}

// Compare is the call compare.
func (Prettier) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	rules, folders, severity := ask(req.Packages)
	named := false
	for _, f := range req.Own {
		found := weakens(f.Data.Raw())
		if err := ownLines("/own", f.Path, f.Data.Raw()); err != nil && len(found) == 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		at := places(f.Data.Raw())
		for _, w := range found {
			looser := true
			for _, rule := range rules {
				named = true
				out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: at[w.at], EndLine: at[w.at], Rule: rule, Folders: folders,
					Verdict: wire.VerdictWeaker, Ours: word(string(severity)), Theirs: word(w.theirs), Looser: &looser})
			}
		}
	}
	for _, f := range req.Built {
		// The shown file is no config of Prettier's.
		if path.Base(f.Path) != presetName {
			continue
		}
		found := weakens(f.Data.Raw())
		if err := ownLines("/built", f.Path, f.Data.Raw()); err != nil && len(found) == 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		// What the project's own file says is named there.
		if len(found) > 0 && !named {
			named = true
			for _, rule := range rules {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders})
			}
		}
	}
	return out, nil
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
