package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Changie provides build and compare.
type Changie struct{ plugin.Unsupported }

// dirKey is the one entry: the folder of unreleased changes.
const dirKey = "unreleasedDir"

// builtName is the reference file Build writes.
const builtName = "changie.yaml"

const header = "# changie does not read this file. It holds what the rules ask of the project's own config, which gragas\n" +
	"# compares with it.\n"

// wanted is the folder the entries ask, "" where none gives a value, and the rules that ask it, each with the folders
// it holds in.
type wanted struct {
	dir   string
	rules map[string][]string
}

// read is what the entries ask. An entry that is off asks nothing, and one with no value is listed in blank.
func read(packages []wire.BuildPackage) (w wanted, blank []wire.NotDone, err error) {
	w = wanted{rules: map[string][]string{}}
	for i, pkg := range packages {
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			if e.Key != dirKey {
				return w, nil, plugin.Refusedf(at+"/key", "the changie plugin has the entry %s, not %q", dirKey, e.Key)
			}
			if o := strings.TrimSpace(string(e.Options)); o != "" && o != "null" {
				return w, nil, plugin.Refusedf(at+"/options", "%s has no options", e.Key)
			}
			if e.Off {
				continue
			}
			if v := strings.TrimSpace(string(e.Value)); v == "" || v == "null" {
				for _, r := range e.Rules {
					blank = append(blank, wire.NotDone{Rule: r, What: "value", Folders: []string{pkg.Folder}, Why: "the entry " + e.Key + " has no value, so nothing is compared"})
				}
				continue
			}
			var dir string
			if json.Unmarshal(e.Value, &dir) != nil || dir == "" {
				return w, nil, plugin.Refusedf(at+"/value", "%s takes a folder's name", dirKey)
			}
			if w.dir != "" && w.dir != dir {
				return w, nil, plugin.Refusedf(at+"/value", "%s is given two folders", dirKey)
			}
			w.dir = dir
			for _, r := range e.Rules {
				if !slices.Contains(w.rules[r], pkg.Folder) {
					w.rules[r] = append(w.rules[r], pkg.Folder)
				}
			}
		}
	}
	return w, blank, nil
}

// Build writes the reference file. It judges no run, which each rule's not_done says.
func (Changie) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own yet: delete project.yaml")
	}
	w, notDone, err := read(req.Packages)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	text, err := json.Marshal(struct {
		Dir string `json:"unreleasedDir,omitempty"`
	}{w.dir})
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the reference file did not encode: %v", err)
	}
	for _, r := range slices.Sorted(maps.Keys(w.rules)) {
		notDone = append(notDone, wire.NotDone{Rule: r, What: "run", Folders: w.rules[r], Why: "no run of changie is judged: the project's own config is compared"})
		if slices.ContainsFunc(req.Changed, func(c wire.RuleChange) bool { return c.Rule == r }) {
			notDone = append(notDone, wire.NotDone{Rule: r, What: "value", Folders: w.rules[r], Why: "the plugin takes no value from a project"})
		}
	}
	if notDone == nil {
		notDone = []wire.NotDone{}
	}
	return wire.BuildResponse{Files: []wire.BuiltFile{{Path: builtName, Text: header + string(text) + "\n", Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: notDone}, nil
}

// Compare holds unreleasedDir of the project's own config to the folder the entries ask.
func (Changie) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	w, _, err := read(req.Packages)
	if err != nil {
		return wire.CompareResponse{}, err
	}
	if w.dir == "" {
		return out, nil
	}
	// With no config of the project's there is nothing to compare, and every rule asked is missing.
	if len(req.Own) == 0 {
		for _, r := range slices.Sorted(maps.Keys(w.rules)) {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: w.rules[r]})
		}
	}
	for _, f := range req.Own {
		var doc yaml.Node
		var c struct {
			Dir string `yaml:"unreleasedDir"`
		}
		err := yaml.Unmarshal(f.Data.Raw(), &doc)
		if err == nil {
			err = yaml.Unmarshal(f.Data.Raw(), &c)
		}
		if err != nil {
			why, _, _ := strings.Cut(err.Error(), "\n")
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: why})
			continue
		}
		// an empty one stays empty, which Clean would make "."
		if c.Dir == w.dir || c.Dir != "" && path.Clean(c.Dir) == path.Clean(w.dir) {
			continue
		}
		ours, _ := json.Marshal(w.dir)
		theirs, _ := json.Marshal(c.Dir)
		looser := true
		line := lineOf(&doc, dirKey)
		for _, r := range slices.Sorted(maps.Keys(w.rules)) {
			out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: line, EndLine: line, Rule: r, Folders: w.rules[r],
				Verdict: wire.VerdictWeaker, Ours: ours, Theirs: theirs, Looser: &looser})
		}
	}
	return out, nil
}

// lineOf is the line of a key of the document's mapping, 1 where it has none.
func lineOf(doc *yaml.Node, key string) int {
	if len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		for n := doc.Content[0].Content; len(n) > 1; n = n[2:] {
			if n[0].Value == key {
				return n[0].Line
			}
		}
	}
	return 1
}
