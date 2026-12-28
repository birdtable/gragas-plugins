package main

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// config is what of a GoReleaser config the entries are about.
type config struct {
	Archives  []archive `yaml:"archives"`
	Changelog struct {
		Disable any `yaml:"disable"`
	} `yaml:"changelog"`
}

type archive struct {
	Format  string `yaml:"format"`
	Formats any    `yaml:"formats"`
	Files   []any  `yaml:"files"`
	Meta    bool   `yaml:"meta"`
}

// binaryOnly reports an archive that is the bare binary, which holds no other file.
func (a archive) binaryOnly() bool {
	switch f := a.Formats.(type) {
	case nil:
		return a.Format == "binary"
	case string:
		return f == "binary"
	case []any:
		return slices.Contains(f, any("binary"))
	}
	return false
}

// lacks are the wanted files the archive does not hold. With no files of its own an archive takes GoReleaser's
// defaults, which are LICENSE, README and CHANGELOG, in any ending.
func (a archive) lacks(files []string) []string {
	srcs := []string{"LICENSE*", "README*", "CHANGELOG*"}
	if len(a.Files) > 0 {
		srcs = nil
		for _, f := range a.Files {
			switch f := f.(type) {
			case string:
				srcs = append(srcs, f)
			case map[string]any:
				if src, ok := f["src"].(string); ok {
					srcs = append(srcs, src)
				}
			}
		}
	}
	return slices.DeleteFunc(slices.Clone(files), func(name string) bool {
		return !a.binaryOnly() && slices.ContainsFunc(srcs, func(src string) bool { return matches(src, name) })
	})
}

// Compare holds each archive of the project's own config to the files the entries ask, and changelog.disable to the
// value they ask.
func (Goreleaser) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	w, _, err := read(req.Packages)
	if err != nil {
		return wire.CompareResponse{}, err
	}
	files := slices.Sorted(maps.Keys(w.files))
	for _, f := range req.Own {
		var c config
		var doc yaml.Node
		err := errors.Join(yaml.Unmarshal(f.Data.Raw(), &c), yaml.Unmarshal(f.Data.Raw(), &doc))
		if err != nil {
			why, _, _ := strings.Cut(err.Error(), "\n")
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: why})
			continue
		}
		var root *yaml.Node
		if len(doc.Content) > 0 {
			root = doc.Content[0]
		}
		weaker := func(line int, ours, theirs any, rules bindings) {
			o, _ := json.Marshal(ours)
			t, _ := json.Marshal(theirs)
			looser := true
			for _, r := range slices.Sorted(maps.Keys(rules)) {
				out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: line, EndLine: line, Rule: r, Folders: rules[r],
					Verdict: wire.VerdictWeaker, Ours: o, Theirs: t, Looser: &looser})
			}
		}
		if len(files) > 0 {
			key, list := at(root, "archives")
			archives := c.Archives
			if len(archives) == 0 {
				archives = []archive{{}}
			}
			for i, a := range archives {
				missing := a.lacks(files)
				if a.Meta || len(missing) == 0 {
					continue
				}
				line := 1
				if key != nil {
					line = key.Line
				}
				if list != nil && list.Kind == yaml.SequenceNode && i < len(list.Content) {
					line = list.Content[i].Line
				}
				weaker(line, files, "an archive without "+strings.Join(missing, " and "), w.filesBy)
			}
		}
		if w.disable != nil {
			// A string is a template, which can answer either way.
			theirs := c.Changelog.Disable
			if theirs == nil {
				theirs = false
			}
			if theirs != any(*w.disable) {
				line := 1
				_, changelog := at(root, "changelog")
				if key, _ := at(changelog, "disable"); key != nil {
					line = key.Line
				}
				weaker(line, *w.disable, theirs, w.changelogBy)
			}
		}
	}
	return out, nil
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
