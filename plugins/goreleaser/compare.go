package main

import (
	"encoding/json"
	"errors"
	"fmt"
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
	// Overrides give one platform another format than the archive's.
	Overrides []override `yaml:"format_overrides"`
}

type override struct {
	Goos    string `yaml:"goos"`
	Format  string `yaml:"format"`
	Formats any    `yaml:"formats"`
}

// binaryOnly reports an archive that is the bare binary, which holds no other file.
func (a archive) binaryOnly() bool { return isBinary(a.Format, a.Formats) }

// isBinary reports that one of the formats is binary. GoReleaser adds format to formats, so both count.
func isBinary(format string, formats any) bool {
	switch f := formats.(type) {
	case string:
		return format == "binary" || f == "binary"
	case []any:
		return format == "binary" || slices.Contains(f, any("binary"))
	}
	return format == "binary"
}

// lacks are the wanted files the archive does not hold. With no files of its own an archive takes GoReleaser's
// defaults, which are LICENSE, README and CHANGELOG, in any ending. unread is its first pattern with a `**` or a
// `{`, which GoReleaser's globs take and path.Match does not: with one, a file that looks missing may be held.
func (a archive) lacks(files []string) (missing []string, unread string) {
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
	missing = slices.DeleteFunc(slices.Clone(files), func(name string) bool {
		return !a.binaryOnly() && slices.ContainsFunc(srcs, func(src string) bool { return matches(src, name) })
	})
	i := slices.IndexFunc(srcs, func(src string) bool { return strings.Contains(src, "**") || strings.Contains(src, "{") })
	if i >= 0 && !a.binaryOnly() && len(missing) > 0 {
		unread = srcs[i]
	}
	return missing, unread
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
	// With no config of the project's there is nothing to compare, and every rule asked is missing.
	if len(req.Own) == 0 {
		asked := bindings{}
		for _, by := range []bindings{w.filesBy, w.changelogBy} {
			for r, folders := range by {
				for _, folder := range folders {
					if !slices.Contains(asked[r], folder) {
						asked[r] = append(asked[r], folder)
					}
				}
			}
		}
		for _, r := range slices.Sorted(maps.Keys(asked)) {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: asked[r]})
		}
	}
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
				if a.Meta {
					continue
				}
				line := 1
				if key != nil {
					line = key.Line
				}
				var entry *yaml.Node
				if list != nil && list.Kind == yaml.SequenceNode && i < len(list.Content) {
					entry = list.Content[i]
					line = entry.Line
				}
				if missing, pattern := a.lacks(files); pattern != "" {
					out.Unseen = append(out.Unseen, wire.Unread{File: f.Path, Why: fmt.Sprintf("line %d: this plugin does not read the pattern %q, "+
						"so whether the archive holds %s is not told", line, pattern, strings.Join(missing, " and "))})
				} else if len(missing) > 0 {
					weaker(line, files, "an archive without "+strings.Join(missing, " and "), w.filesBy)
				}
				// A platform that ships as the bare binary ships none of the files.
				_, overrides := at(entry, "format_overrides")
				for j, o := range a.Overrides {
					if a.binaryOnly() || !isBinary(o.Format, o.Formats) {
						continue
					}
					own := line
					if overrides != nil && overrides.Kind == yaml.SequenceNode && j < len(overrides.Content) {
						own = overrides.Content[j].Line
					}
					weaker(own, files, "a bare binary for "+o.Goos+", without "+strings.Join(files, " and "), w.filesBy)
				}
			}
		}
		if w.disable != nil {
			theirs := c.Changelog.Disable
			if theirs == nil {
				theirs = false
			}
			line := 1
			_, changelog := at(root, "changelog")
			if key, _ := at(changelog, "disable"); key != nil {
				line = key.Line
			}
			// A string is a template, which can answer either way.
			if _, template := theirs.(string); template {
				out.Unseen = append(out.Unseen, wire.Unread{File: f.Path, Why: fmt.Sprintf("line %d: changelog.disable is a string, which is "+
					"a template and can answer either way", line)})
			} else if theirs != any(*w.disable) {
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
