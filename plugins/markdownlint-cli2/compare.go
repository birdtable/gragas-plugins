package main

import (
	"encoding/json"
	"errors"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// Compare holds the project's own config, and the one file it extends, against the entries, rule by rule.
// markdownlint prints no config in effect, so the files are what is read. Ours is what the entries say; the built file
// answers one question only: whether the tool is given it.

// said is one key of an own file that sets a rule, the last one that does, and the rule's state in each order of keys.
type said struct {
	file      string
	line, end int
	states    [2]state
}

// Compare says how each rule the project's files set stands against the entries.
func (Markdownlint) Compare(r wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	given, built := map[string]state{}, newObject()
	// folder is the project's, from the repository's root, which the built file stands in; "" is the root.
	folder := ""
	for _, f := range r.Built {
		if path.Base(f.Path) != presetName {
			continue
		}
		if at, under := strings.CutSuffix(path.Dir(f.Path), "/"+presetsDir); under {
			folder = at
		}
		p, err := parseConfig(wire.Config{Path: f.Path, Data: &f.Data}, 0, folder)
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: why(err)})
			continue
		}
		given, built = effective(p.rules), p.rules
	}
	own, unread := ownKeys(r.Own, built, folder)
	out.Unread = append(out.Unread, unread...)

	ids, _ := ruleTable()
	asked := map[string]bool{}
	for _, pkg := range r.Packages {
		folders := []string{pkg.Folder}
		for _, e := range pkg.Entries {
			asked[e.Key] = true
			want := wanted(e.PresetEntry)
			if want.on && !reflect.DeepEqual(given[e.Key], want) {
				for _, rule := range e.Rules {
					out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders})
				}
			}
			o, set := own[e.Key]
			if !set {
				continue
			}
			got := judged(o.states, want)
			differs := slices.ContainsFunc(o.states[:], func(s state) bool { return !reflect.DeepEqual(s.options, want.options) })
			if want.on && o.states[0].on && o.states[1].on && differs {
				out.Unread = append(out.Unread, wire.Unread{File: o.file, Why: e.Key + " has other options than the rulebook's, and which is tighter cannot be told"})
				continue
			}
			line := wire.CompareLine{File: o.file, Line: o.line, EndLine: o.end, Folders: folders, Verdict: wire.VerdictCovered, Ours: value(level(want)), Theirs: value(level(got))}
			if a, b := strength(got), strength(want); a != b {
				looser := a < b
				line.Looser = &looser
				line.Verdict = wire.VerdictStricter
				if looser {
					line.Verdict = wire.VerdictWeaker
				}
			}
			for _, rule := range e.Rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
	}
	for _, id := range ids {
		if o, set := own[id]; set && (o.states[0].on || o.states[1].on) && !asked[id] {
			out.Lines = append(out.Lines, wire.CompareLine{File: o.file, Line: o.line, EndLine: o.end, Folders: []string{}, Verdict: wire.VerdictExtra, Theirs: value(id)})
		}
	}
	return out, nil
}

// wanted is the state an entry asks of its rule, as effective reads the built file.
func wanted(e wire.PresetEntry) state {
	if e.Off {
		return state{}
	}
	s := state{on: true, warning: e.Severity == wire.SeverityWarning || e.Trial}
	options := map[string]any{}
	if len(e.Options) > 0 {
		d := json.NewDecoder(strings.NewReader(string(e.Options)))
		d.UseNumber()
		if d.Decode(&options) == nil && len(options) > 0 {
			s.options = options
		}
	}
	return s
}

func strength(s state) int {
	switch {
	case !s.on:
		return 0
	case s.warning:
		return 1
	}
	return 2
}

func level(s state) string {
	return []string{"off", "warning", "error"}[strength(s)]
}

// value is v as a value of an answer: a string always marshals.
func value(v string) wire.Value {
	b, _ := json.Marshal(v)
	return b
}

// ownKeys is, for each rule the project's config sets, the key that counts: of the extended file, then of the main, over
// the built file's keys. folder is the project's, where markdownlint finds the config.
func ownKeys(own []wire.File, built *object, folder string) (map[string]said, []wire.Unread) {
	out := map[string]said{}
	var unread []wire.Unread
	main, i, found := winningConfig(own, folder)
	if !found {
		where := "at the root"
		if folder != "" {
			where = "in " + folder
		}
		for _, f := range own {
			unread = append(unread, wire.Unread{File: f.Path, Why: "no config markdownlint finds by its name stands " + where + " to extend it"})
		}
		return out, unread
	}
	m, err := parseConfig(wire.Config{Path: main.Path, Data: &main.Data}, i, folder)
	if err != nil {
		return out, []wire.Unread{{File: main.Path, Why: why(err)}}
	}
	read := []wire.File{main}
	rules := []parsed{m}
	if m.extends != "" && !namesBuilt(m) {
		name := path.Join(path.Dir(m.path), m.extends)
		j := slices.IndexFunc(own, func(f wire.File) bool { return f.Path == name })
		if j < 0 {
			unread = append(unread, wire.Unread{File: main.Path, Why: "it extends " + m.extends + ", which was not given"})
		} else if base, err := parseConfig(wire.Config{Path: own[j].Path, Data: &own[j].Data}, j, folder); err != nil {
			unread = append(unread, wire.Unread{File: own[j].Path, Why: why(err)})
			read = append(read, own[j])
		} else {
			read, rules = []wire.File{own[j], main}, []parsed{base, m}
		}
	}
	for _, f := range own {
		if !slices.ContainsFunc(read, func(r wire.File) bool { return r.Path == f.Path }) {
			unread = append(unread, wire.Unread{File: f.Path, Why: "markdownlint does not read it through " + main.Path + ", or lays it over in its own way"})
		}
	}
	_, aliases := ruleTable()
	for _, p := range rules {
		at := keyLines(read[slices.IndexFunc(read, func(f wire.File) bool { return f.Path == p.path })])
		for _, k := range p.rules.keys {
			if strings.EqualFold(k, "default") {
				if truthy(p.rules.vals[k]) {
					unread = append(unread, wire.Unread{File: p.path, Why: "default turns on rules no key names, which are not listed"})
				}
				continue
			}
			for _, id := range aliases[strings.ToUpper(k)] {
				out[id] = said{file: p.path, line: at[k][0], end: at[k][1]}
			}
		}
	}
	layers := []*object{built}
	for _, p := range rules {
		layers = append(layers, p.rules)
	}
	merged(out, layers)
	return out, unread
}

// merged is each rule's state in the built file and the project's keys as one object, in both orders it may have: a key
// that two files hold stands either where the lower file has it or where the upper one does, and a later key wins over an
// earlier one that names the same rule.
func merged(out map[string]said, layers []*object) {
	kept, moved := newObject(), newObject()
	for _, o := range layers {
		for _, k := range o.keys {
			if k == "extends" {
				continue
			}
			kept.set(k, o.vals[k])
			moved.keys = slices.DeleteFunc(moved.keys, func(h string) bool { return h == k })
			delete(moved.vals, k)
			moved.set(k, o.vals[k])
		}
	}
	first, second := effective(kept), effective(moved)
	for id, o := range out {
		o.states = [2]state{first[id], second[id]}
		out[id] = o
	}
}

// judged is the one of a rule's states to answer with: the weakest, or where neither is weaker than asked, the stricter.
func judged(states [2]state, want state) state {
	low, high := states[0], states[1]
	if strength(low) > strength(high) {
		low, high = high, low
	}
	if strength(low) < strength(want) {
		return low
	}
	return high
}

// why is a refusal in its own words, without where it points in a request this one is not.
func why(err error) string {
	var refused *wire.Error
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}

// keyLines is the first and last line of each key of a config's rules object, in a file parseConfig has read.
func keyLines(f wire.File) map[string][2]int {
	text := f.Data.Text()
	cli2 := strings.Contains(path.Base(f.Path), ".markdownlint-cli2.")
	out := map[string][2]int{}
	if ext := path.Ext(f.Path); ext == ".yaml" || ext == ".yml" {
		var doc yaml.Node
		if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) != 1 {
			return out
		}
		top := doc.Content[0]
		if cli2 {
			for i := 0; i+1 < len(top.Content); i += 2 {
				if top.Content[i].Value == "config" {
					top = top.Content[i+1]
					break
				}
			}
		}
		for i := 0; i+1 < len(top.Content); i += 2 {
			k := top.Content[i]
			out[k.Value] = [2]int{k.Line, max(k.Line, lastLine(top.Content[i+1]))}
		}
		return out
	}
	plainText := plainJSON(text)
	var walk func(from, to int, inConfig bool)
	walk = func(from, to int, inConfig bool) {
		d := json.NewDecoder(strings.NewReader(plainText[from:to]))
		if t, err := d.Token(); err != nil || t != json.Delim('{') {
			return
		}
		lineAt := func(offset int64) int { return 1 + strings.Count(plainText[:from+int(offset)], "\n") }
		for d.More() {
			t, err := d.Token()
			k, ok := t.(string)
			if err != nil || !ok {
				return
			}
			line := lineAt(d.InputOffset())
			var raw json.RawMessage
			if d.Decode(&raw) != nil {
				return
			}
			end := from + int(d.InputOffset())
			switch {
			case cli2 && !inConfig && k == "config":
				walk(end-len(raw), end, true)
			case !cli2 || inConfig:
				out[k] = [2]int{line, lineAt(d.InputOffset())}
			}
		}
	}
	walk(0, len(plainText), false)
	return out
}

func lastLine(n *yaml.Node) int {
	last := n.Line
	for _, c := range n.Content {
		last = max(last, lastLine(c))
	}
	return last
}
