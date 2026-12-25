package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// compare holds the project's own rule documents against the rule book's entries, a rule by its id. ast-grep prints no
// config in effect, so the files are what is read.

const (
	verdictCovered  = "covered"
	verdictStricter = "stricter"
	verdictWeaker   = "weaker"
	verdictExtra    = "extra"
)

type packageEntries struct {
	Folder  string             `json:"folder"`
	Entries []wire.PresetEntry `json:"entries"`
}

type compareRequest struct {
	Packages []packageEntries
	Own      []wire.File
}

type comparedLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	Verdict string   `json:"verdict"`
	Ours    any      `json:"ours,omitempty"`
	Theirs  any      `json:"theirs,omitempty"`
	Looser  *bool    `json:"looser,omitempty"`
}

type missingRule struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type unreadFile struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

type compareResponse struct {
	Lines   []comparedLine `json:"lines"`
	Missing []missingRule  `json:"missing"`
	Unread  []unreadFile   `json:"unread"`
}

// ownRule is one document of an own file, its members and where it stands.
type ownRule struct {
	file      string
	line, end int
	// severityAt is the line of its severity, or its first line where it names none.
	severityAt int
	members    map[string]any
}

// matching are the members of a rule that say what it matches; message, note and url do not.
var matching = []string{"language", "constraints", "utils", "transform", "files", "ignores"}

// strengths orders a severity as ast-grep has them.
var strengths = map[string]int{"off": 0, "hint": 1, "info": 1, "warning": 2, "error": 3}

func ownRules(f wire.File) ([]ownRule, error) {
	if f.Data == nil {
		return nil, errors.New("sent without its bytes")
	}
	var out []ownRule
	dec := yaml.NewDecoder(bytes.NewReader(f.Data.Raw()))
	for {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return nil, errors.New("a document is not one rule, a mapping")
		}
		n := doc.Content[0]
		var b bytes.Buffer
		if err := nodeJSON(&b, n); err != nil {
			return nil, err
		}
		r := ownRule{file: f.Path, line: n.Line, end: lastLine(n), severityAt: n.Line}
		if err := json.Unmarshal(b.Bytes(), &r.members); err != nil {
			return nil, err
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].Value == "severity" {
				r.severityAt = n.Content[i].Line
			}
		}
		out = append(out, r)
	}
}

func lastLine(n *yaml.Node) int {
	last := n.Line
	// A block scalar starts on the line of its mark, and its text follows it.
	if n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		last += strings.Count(strings.TrimRight(n.Value, "\n"), "\n") + 1
	}
	for _, c := range n.Content {
		last = max(last, lastLine(c))
	}
	return last
}

// sameMatch is whether the project's rule matches what the rule book's does.
func sameMatch(ours wire.PresetEntry, theirs map[string]any) bool {
	var value any
	options := map[string]any{}
	if json.Unmarshal(ours.Value, &value) != nil {
		return false
	}
	if len(ours.Options) > 0 && json.Unmarshal(ours.Options, &options) != nil {
		return false
	}
	if !reflect.DeepEqual(value, theirs["rule"]) {
		return false
	}
	return !slices.ContainsFunc(matching, func(m string) bool { return !reflect.DeepEqual(options[m], theirs[m]) })
}

func compare(r compareRequest) compareResponse {
	out := compareResponse{Lines: []comparedLine{}, Missing: []missingRule{}, Unread: []unreadFile{}}
	var own []ownRule
	for _, f := range r.Own {
		rules, err := ownRules(f)
		if err != nil {
			out.Unread = append(out.Unread, unreadFile{File: f.Path, Why: err.Error()})
			continue
		}
		own = append(own, rules...)
	}
	asked := map[string]bool{}
	for _, pkg := range r.Packages {
		folders := []string{pkg.Folder}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			found := false
			for _, o := range own {
				if id, _ := o.members["id"].(string); id != ours.Key {
					continue
				}
				found = true
				if !sameMatch(ours, o.members) {
					out.Unread = append(out.Unread, unreadFile{File: o.file, Why: pkg.Folder + ": " + ours.Key + " matches something else than the rulebook's rule, and the two cannot be compared"})
					continue
				}
				severity, _ := o.members["severity"].(string)
				if severity == "" {
					severity = "hint"
				}
				got, known := strengths[severity]
				if !known {
					out.Unread = append(out.Unread, unreadFile{File: o.file, Why: pkg.Folder + ": " + ours.Key + " has a severity ast-grep has no level for"})
					continue
				}
				line := comparedLine{File: o.file, Line: o.severityAt, EndLine: o.severityAt, Folders: folders, Verdict: verdictCovered, Ours: ours.Severity, Theirs: severity}
				if want := strengths[string(ours.Severity)]; got != want {
					looser := got < want
					line.Looser = &looser
					line.Verdict = verdictStricter
					if looser {
						line.Verdict = verdictWeaker
					}
				}
				for _, rule := range ours.Rules {
					line.Rule = rule
					out.Lines = append(out.Lines, line)
				}
			}
			if !found {
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, missingRule{Rule: rule, Folders: folders})
				}
			}
		}
	}
	for _, o := range own {
		if id, _ := o.members["id"].(string); !asked[id] && o.members["severity"] != "off" {
			out.Lines = append(out.Lines, comparedLine{File: o.file, Line: o.line, EndLine: o.end, Folders: []string{}, Verdict: verdictExtra, Theirs: id})
		}
	}
	return out
}
