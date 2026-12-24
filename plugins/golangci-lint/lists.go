package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The SDK's merge takes a list the project writes whole, so one entry of the project's would switch off every entry of
// the rulebook's. These lists hold the entries of the rulebook's file whatever the project writes: linters.enable,
// depguard's deny, forbidigo's forbid, revive's rules, gomodguard_v2's blocked and the exclusion rules are joined, and any
// other list must start with the rulebook's entries, since its order may count. What would take an entry out another way is refused by its name, and so is an exclusion that
// covers every path or a setting that replaces one of the rulebook's (exclusions.go).

// lists is one join: what the project's file would take out, or contradict, and whether the merged document changed.
type lists struct {
	lost    []string
	changed bool
	// own is the join of build: a row the project writes over one of the rulebook's takes its place, and compare
	// answers what it weakens.
	own bool
}

// joinLists writes into merged the lists of preset and theirs, the project's file, and answers what is refused.
func joinLists(preset, theirs, merged *yaml.Node) lists {
	var l lists
	l.disabled(preset, theirs)
	l.narrowed(preset, theirs)
	l.hidden(preset, theirs)
	if f, err := fold(preset); err == nil {
		l.excluded(preset, theirs, rulebookLinters(preset, f))
	}
	for _, at := range [][]string{{"issues"}, {"linters", "exclusions"}, {"linters", "settings"}} {
		if had := valueAt(preset, at); had != nil && had.Kind == yaml.MappingNode {
			l.held(had, theirs, at)
		}
	}
	l.walk(preset, theirs, merged, nil)
	l.severity(preset, theirs)
	return l
}

// linterName is a linter's name lower-cased, and staticcheck for gosimple and stylecheck, its names before v2: the tool's
// schema still lists them, so they are refused as staticcheck.
func linterName(written string) string {
	switch name := strings.ToLower(written); name {
	case "gosimple", "stylecheck":
		return "staticcheck"
	default:
		return name
	}
}

// disabled refuses what takes a linter the rulebook has on out of the set: a disable of it under any spelling the tool
// takes, a disable that is no list, since the tool splits a string on the comma, and fast-only, which drops each slow
// linter.
func (l *lists) disabled(preset, theirs *yaml.Node) {
	var on []string
	if f, err := fold(preset); err == nil {
		on = rulebookLinters(preset, f)
	}
	disable := valueAt(theirs, []string{"linters", "disable"})
	if fast := valueAt(theirs, []string{"linters", "fast-only"}); fast != nil && text(fast) != "false" {
		l.lost = append(l.lost, "linters.fast-only drops the slow linters the rulebook enables")
	}
	if disable != nil && disable.Kind != yaml.SequenceNode && disable.Tag != "!!null" {
		l.lost = append(l.lost, "linters.disable is no list, and the tool reads a string as the linters it names")
	}
	if disable == nil {
		return
	}
	for _, d := range disable.Content {
		turned := linterName(d.Value)
		if slices.ContainsFunc(on, func(name string) bool { return strings.EqualFold(name, turned) }) {
			l.lost = append(l.lost, fmt.Sprintf("linters.disable turns off %s, which the rulebook has on", turned))
		}
	}
}

// walk goes down the mappings that preset and theirs both hold, at the path at.
func (l *lists) walk(preset, theirs, merged *yaml.Node, at []string) {
	switch {
	case preset.Kind == yaml.MappingNode && theirs.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(preset.Content); i += 2 {
			key := preset.Content[i].Value
			if t, m := child(theirs, key), child(merged, key); t != nil && m != nil {
				l.walk(preset.Content[i+1], t, m, append(slices.Clone(at), strings.ToLower(key)))
			}
		}
	case preset.Kind == yaml.SequenceNode && theirs.Kind == yaml.SequenceNode:
		l.list(preset, theirs, merged, at)
	}
}

// narrowed refuses what a project may add to a depguard rule of the rulebook that takes a deny of it out: allow, and
// another set of files or list mode than the rulebook's. Each is looked up as the tool reads a key, so a dotted or
// cased spelling is the same key.
func (l *lists) narrowed(preset, theirs *yaml.Node) {
	rules := []string{"linters", "settings", "depguard", "rules"}
	had := valueAt(preset, rules)
	if had == nil {
		return
	}
	for i := 0; i+1 < len(had.Content); i += 2 {
		for _, key := range []string{"allow", "files", "list-mode"} {
			at := append(slices.Clone(rules), strings.ToLower(had.Content[i].Value), key)
			now, was := valueAt(theirs, at), valueAt(preset, at)
			if now != nil && (was == nil || text(was) != text(now)) {
				l.lost = append(l.lost, fmt.Sprintf("%s changes which imports the rulebook's deny holds for", strings.Join(at, ".")))
			}
		}
	}
}

// list is one list both files hold.
func (l *lists) list(preset, theirs, merged *yaml.Node, at []string) {
	path := strings.Join(at, ".")
	var key func(*yaml.Node) string
	switch {
	case path == "linters.enable", l.own && path == "linters.disable":
		key = text
	case len(at) == 6 && strings.Join(at[:4], ".") == "linters.settings.depguard.rules" && at[5] == "deny":
		key = members("pkg")
	case path == "linters.settings.revive.rules":
		// The tool keeps the last row of a name, so a second row of one would replace the rulebook's.
		key = members("name")
	case path == "linters.settings.forbidigo.forbid":
		key = members("pattern", "pkg")
	case path == "linters.settings.gomodguard_v2.blocked":
		key = members("module")
	case path == "linters.exclusions.rules":
		// A row the project adds is held to a bounded path by excluded (exclusions.go).
		key = text
	default:
		l.startsWith(preset, theirs, path)
		return
	}
	joined := slices.Clone(preset.Content)
	for _, t := range theirs.Content {
		i := slices.IndexFunc(joined, func(j *yaml.Node) bool { return key(j) == key(t) })
		switch {
		case i < 0:
			joined = append(joined, t)
		case text(joined[i]) != text(t) && l.own:
			joined[i] = t
		case text(joined[i]) != text(t):
			l.lost = append(l.lost, fmt.Sprintf("%s holds %s, and the project's file writes it as %s", path, text(joined[i]), text(t)))
		}
	}
	merged.Content, l.changed = joined, true
}

// startsWith holds a list that is not joined to the rulebook's entries, first and in order.
func (l *lists) startsWith(preset, theirs *yaml.Node, path string) {
	same := func(a, b *yaml.Node) bool { return text(a) == text(b) }
	if len(theirs.Content) >= len(preset.Content) && slices.EqualFunc(preset.Content, theirs.Content[:len(preset.Content)], same) {
		return
	}
	var gone []string
	for _, p := range preset.Content {
		if !slices.ContainsFunc(theirs.Content, func(t *yaml.Node) bool { return same(p, t) }) {
			gone = append(gone, text(p))
		}
	}
	if len(gone) == 0 {
		l.lost = append(l.lost, path+" must start with the rulebook's entries, in their order, since the order of this list counts")
		return
	}
	l.lost = append(l.lost, fmt.Sprintf("%s would lose %s", path, strings.Join(gone, ", ")))
}

// child is the value of the key written exactly so in the mapping m, nil for none.
func child(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// members is the key of a row by the members named, and by the whole row where it is no mapping.
func members(names ...string) func(*yaml.Node) string {
	return func(n *yaml.Node) string {
		if n.Kind != yaml.MappingNode {
			return text(n)
		}
		var key []string
		for _, name := range names {
			v := ""
			if c := valueAt(n, []string{name}); c != nil {
				v = text(c)
			}
			key = append(key, v)
		}
		return strings.Join(key, "\x00")
	}
}

// text is a value as JSON with its keys sorted, for comparing two values and naming one.
func text(n *yaml.Node) string {
	var v any
	if err := n.Decode(&v); err != nil {
		return n.Value
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return n.Value
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// writeJSON writes a document that was read from JSON as compact JSON, each mapping's keys in the document's order.
func writeJSON(b *bytes.Buffer, n *yaml.Node) {
	switch n.Kind {
	case yaml.MappingNode, yaml.SequenceNode:
		open, shut := byte('['), byte(']')
		if n.Kind == yaml.MappingNode {
			open, shut = '{', '}'
		}
		b.WriteByte(open)
		for i, c := range n.Content {
			switch {
			case n.Kind == yaml.MappingNode && i%2 == 1:
				b.WriteByte(':')
			case i > 0:
				b.WriteByte(',')
			}
			writeJSON(b, c)
		}
		b.WriteByte(shut)
	default:
		if n.Tag == "!!str" {
			b.WriteString(text(n))
			return
		}
		b.WriteString(n.Value)
	}
}
