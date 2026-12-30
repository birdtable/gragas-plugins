package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare lists each ignore of the project's own file, and each runner label that matches any name. A pattern is over
// a problem's message, whatever its kind, so it loosens every rule that an entry that is on holds; such a label
// loosens the rules of runner-label. Other runner labels and the config variables are the project's own.
func (Actionlint) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	rules, folders := bound(req.Packages, "")
	runnerRules, runnerFolders := bound(req.Packages, "runner-label")
	for _, f := range req.Own {
		theirs, err := decodeConfig(f.Data.Text())
		var doc yaml.Node
		if err == nil {
			err = yaml.Unmarshal(f.Data.Raw(), &doc)
		}
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		weaker := func(start, end int, what string, rules []string, folders map[string][]string) {
			said, _ := json.Marshal(what)
			l := wire.CompareLine{File: f.Path, Line: start, EndLine: end, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: said}
			if len(rules) == 0 {
				out.Lines = append(out.Lines, l)
			}
			looser := true
			for _, r := range rules {
				l.Rule, l.Folders, l.Verdict, l.Looser = r, folders[r], wire.VerdictWeaker, &looser
				out.Lines = append(out.Lines, l)
			}
		}
		for _, label := range theirs.SelfHostedRunner.Labels {
			if !anyName(label) {
				continue
			}
			line := 1
			if len(doc.Content) > 0 {
				_, runner := at(doc.Content[0], "self-hosted-runner")
				if key, _ := at(runner, "labels"); key != nil {
					line = key.Line
				}
			}
			weaker(line, line, "runner label "+label+" matches any name", runnerRules, runnerFolders)
		}
		for _, glob := range slices.Sorted(maps.Keys(theirs.Paths)) {
			if len(theirs.Paths[glob].Ignore) == 0 {
				continue
			}
			// The patterns themselves, not their count: what the line says changes with any one of them.
			patterns, _ := json.Marshal(slices.Sorted(slices.Values(theirs.Paths[glob].Ignore)))
			start, end := linesOf(&doc, glob)
			weaker(start, end, fmt.Sprintf("ignore in %s: %s", glob, patterns), rules, folders)
		}
	}
	return out, nil
}

// bound is the rules that an entry that is on holds, of kind alone where one is named, sorted, each with the folders
// it holds in.
func bound(packages []wire.BuildPackage, kind string) ([]string, map[string][]string) {
	folders := map[string][]string{}
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off || kind != "" && e.Key != kind {
				continue
			}
			for _, r := range e.Rules {
				if !slices.Contains(folders[r], pkg.Folder) {
					folders[r] = append(folders[r], pkg.Folder)
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(folders)), folders
}

// linesOf are the first and last line of the ignore list of one glob, and 1 where the file writes it by an alias or a
// merge key.
func linesOf(doc *yaml.Node, glob string) (int, int) {
	if len(doc.Content) == 0 {
		return 1, 1
	}
	_, paths := at(doc.Content[0], "paths")
	_, under := at(paths, glob)
	key, value := at(under, "ignore")
	if key == nil {
		return 1, 1
	}
	return key.Line, max(key.Line, last(value))
}

// at is the key and value of name in a mapping, nil where it has none.
func at(n *yaml.Node, name string) (key, value *yaml.Node) {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == name {
			return n.Content[i], n.Content[i+1]
		}
	}
	return nil, nil
}

func last(n *yaml.Node) int {
	line := n.Line
	for _, c := range n.Content {
		line = max(line, last(c))
	}
	return line
}
