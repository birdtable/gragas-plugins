package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// compare holds the project's own rule documents against the rule book's entries, a rule by its id. ast-grep prints no
// config in effect, so the files are what is read. Ours is what the entries say; the built file answers one question
// only: whether ast-grep really gets it.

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
	Built    []wire.File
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
		if twice(n) {
			return nil, errors.New("a key is written twice")
		}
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

// twice is whether a mapping of the document has a key twice, where which one counts cannot be told.
func twice(n *yaml.Node) bool {
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i < len(n.Content); i += 2 {
			if seen[n.Content[i].Value] {
				return true
			}
			seen[n.Content[i].Value] = true
		}
	}
	return slices.ContainsFunc(n.Content, twice)
}

// built is whether a built file's rules give ast-grep what the entry says: the id, what it matches and its severity.
// Where it is left out of folders the built file says so itself, which is no difference.
func built(ours wire.PresetEntry, rules []ownRule) bool {
	var value any
	if json.Unmarshal(ours.Value, &value) != nil {
		return false
	}
	return slices.ContainsFunc(rules, func(r ownRule) bool {
		id, _ := r.members["id"].(string)
		severity, _ := r.members["severity"].(string)
		return id == ours.Key && severity == string(ours.Severity) && reflect.DeepEqual(value, r.members["rule"])
	})
}

// configName is the file that says which folders' rules ast-grep loads. A run takes the nearest one at or above the
// folder it starts in.
const configName = "sgconfig.yml"

// loading is what one of the project's configs loads: the folders, from the repository's root.
type loading struct {
	dirs []string
}

func folderOf(file string) string {
	if dir := path.Dir(file); dir != "." {
		return dir
	}
	return ""
}

func configs(own []wire.File) (map[string]loading, []unreadFile) {
	out := map[string]loading{}
	var unread []unreadFile
	for _, f := range own {
		if path.Base(f.Path) != configName {
			continue
		}
		var config struct {
			RuleDirs []string `yaml:"ruleDirs"`
		}
		dir := folderOf(f.Path)
		if err := yaml.Unmarshal(f.Data.Raw(), &config); err != nil {
			out[dir] = loading{}
			unread = append(unread, unreadFile{File: f.Path, Why: err.Error()})
			continue
		}
		c := loading{}
		for _, d := range config.RuleDirs {
			joined := path.Join(dir, d)
			if joined == "." {
				joined = ""
			}
			c.dirs = append(c.dirs, joined)
		}
		out[dir] = c
	}
	return out, unread
}

func configFor(all map[string]loading, folder string) (loading, bool) {
	for {
		if c, ok := all[folder]; ok {
			return c, true
		}
		if folder == "" {
			return loading{}, false
		}
		folder = folderOf(folder)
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
	all, unread := configs(r.Own)
	out.Unread = append(out.Unread, unread...)
	var given []ownRule
	for _, f := range r.Built {
		read, err := ownRules(f)
		if err != nil {
			out.Unread = append(out.Unread, unreadFile{File: f.Path, Why: err.Error()})
		}
		given = append(given, read...)
	}
	var files []string
	rules := map[string][]ownRule{}
	for _, f := range r.Own {
		if path.Base(f.Path) == configName {
			continue
		}
		files = append(files, f.Path)
		read, err := ownRules(f)
		if err != nil {
			out.Unread = append(out.Unread, unreadFile{File: f.Path, Why: err.Error()})
			continue
		}
		rules[f.Path] = read
	}
	asked := map[string]bool{}
	loaded := map[string]bool{}
	for _, pkg := range r.Packages {
		folders := []string{pkg.Folder}
		config, configured := configFor(all, pkg.Folder)
		var own []ownRule
		for _, f := range files {
			switch {
			case !configured:
				out.Unread = append(out.Unread, unreadFile{File: f, Why: pkg.Folder + ": no " + configName + " at or above the package says that ast-grep loads it"})
			case slices.ContainsFunc(config.dirs, func(d string) bool { return under(f, d) }):
				loaded[f] = true
				own = append(own, rules[f]...)
			}
		}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			if !built(ours, given) {
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, missingRule{Rule: rule, Folders: folders})
				}
				continue
			}
			for _, o := range own {
				if id, _ := o.members["id"].(string); id != ours.Key {
					continue
				}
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
		}
	}
	for _, f := range files {
		for _, o := range rules[f] {
			if id, _ := o.members["id"].(string); loaded[f] && !asked[id] && o.members["severity"] != "off" {
				out.Lines = append(out.Lines, comparedLine{File: o.file, Line: o.line, EndLine: o.end, Folders: []string{}, Verdict: verdictExtra, Theirs: id})
			}
		}
	}
	return out
}
