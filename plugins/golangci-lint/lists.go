package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The SDK's merge takes a list the project writes whole, so one entry of the project's would switch off every entry of
// the rulebook's. In build these lists are joined: linters.enable and disable, depguard's deny, forbidigo's forbid,
// revive's rules, gomodguard_v2's blocked and the exclusion rules. A row the project writes over one of the rulebook's
// takes its place, and compare answers what it weakens. Any other list is the project's as written.

// linterName is a linter's name lower-cased, and staticcheck for gosimple and stylecheck, its names before v2, which the
// tool's schema still lists.
func linterName(written string) string {
	switch name := strings.ToLower(written); name {
	case "gosimple", "stylecheck":
		return "staticcheck"
	default:
		return name
	}
}

// walk goes down the mappings that preset and theirs, the project's file, both hold, at the path at, and writes the
// joined lists into merged.
func walk(preset, theirs, merged *yaml.Node, at []string) {
	switch {
	case preset.Kind == yaml.MappingNode && theirs.Kind == yaml.MappingNode:
		for i := 0; i+1 < len(preset.Content); i += 2 {
			key := preset.Content[i].Value
			if t, m := child(theirs, key), child(merged, key); t != nil && m != nil {
				walk(preset.Content[i+1], t, m, append(slices.Clone(at), strings.ToLower(key)))
			}
		}
	case preset.Kind == yaml.SequenceNode && theirs.Kind == yaml.SequenceNode:
		join(preset, theirs, merged, at)
	}
}

// join is one list both files hold.
func join(preset, theirs, merged *yaml.Node, at []string) {
	path := strings.Join(at, ".")
	var key func(*yaml.Node) string
	switch {
	case path == "linters.enable", path == "linters.disable", path == "formatters.enable", path == "linters.exclusions.rules":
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
	default:
		return
	}
	joined := slices.Clone(preset.Content)
	// Each row's key is made once: making one decodes the row and encodes it. The first row of a key is the one found.
	found := make(map[string]int, len(joined))
	for i, j := range joined {
		if k := key(j); !has(found, k) {
			found[k] = i
		}
	}
	for _, t := range theirs.Content {
		k := key(t)
		if i, held := found[k]; !held {
			found[k] = len(joined)
			joined = append(joined, t)
		} else if text(joined[i]) != text(t) {
			joined[i] = t
		}
	}
	merged.Content = joined
}

func has(m map[string]int, k string) bool {
	_, ok := m[k]
	return ok
}

// child is the value of the key written exactly so in the mapping m, nil for none.
func child(m *yaml.Node, key string) *yaml.Node {
	if m == nil {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// put sets key of the mapping m to v, at its place where m holds the key and at the end where it does not.
func put(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}

// mappingAt is the mapping at key of m, made where there is none.
func mappingAt(m *yaml.Node, key string) *yaml.Node {
	if v := child(m, key); v != nil && v.Kind == yaml.MappingNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	put(m, key, v)
	return v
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
	var plainly bytes.Buffer
	if writeSorted(&plainly, n) {
		return plainly.String()
	}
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

// writeSorted writes n as text's decode and encode would, and is whether it can: a string written as it stands, or
// a list or mapping of such, each key a string written once. That is most of a long config, and needs no decode. It
// leaves anything else to them, with b half written.
func writeSorted(b *bytes.Buffer, n *yaml.Node) bool {
	switch {
	case n.Kind == yaml.ScalarNode && n.Tag == "!!str" && bare(n.Value):
		b.WriteByte('"')
		b.WriteString(n.Value)
		b.WriteByte('"')
		return true
	case n.Kind == yaml.SequenceNode && n.Tag == "!!seq":
		b.WriteByte('[')
		for i, c := range n.Content {
			if i > 0 {
				b.WriteByte(',')
			}
			if !writeSorted(b, c) {
				return false
			}
		}
		b.WriteByte(']')
		return true
	case n.Kind == yaml.MappingNode && n.Tag == "!!map":
		keys := make([]int, 0, len(n.Content)/2)
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
				return false
			}
			keys = append(keys, i)
		}
		slices.SortFunc(keys, func(i, j int) int { return strings.Compare(n.Content[i].Value, n.Content[j].Value) })
		b.WriteByte('{')
		for at, i := range keys {
			if at > 0 {
				if n.Content[keys[at-1]].Value == n.Content[i].Value {
					return false
				}
				b.WriteByte(',')
			}
			if !writeSorted(b, n.Content[i]) {
				return false
			}
			b.WriteByte(':')
			if !writeSorted(b, n.Content[i+1]) {
				return false
			}
		}
		b.WriteByte('}')
		return true
	}
	return false
}

// bare is whether s is written in JSON as it stands, between quotes: printable ASCII, no quote and no backslash. Most
// strings of a config are, and an encoder made for each is most of what a build over a long one costs.
func bare(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < ' ' || c > '~' || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

// writeIndented is writeJSON as json.Indent lays it out with two spaces, written once: an empty mapping or list
// stays on its line.
func writeIndented(b *bytes.Buffer, n *yaml.Node, depth int) {
	if n.Kind != yaml.MappingNode && n.Kind != yaml.SequenceNode {
		writeJSON(b, n)
		return
	}
	open, shut := byte('['), byte(']')
	if n.Kind == yaml.MappingNode {
		open, shut = '{', '}'
	}
	b.WriteByte(open)
	line := func(depth int) {
		b.WriteByte('\n')
		for range depth {
			b.WriteString("  ")
		}
	}
	for i, c := range n.Content {
		switch {
		case n.Kind == yaml.MappingNode && i%2 == 1:
			b.WriteString(": ")
		case i > 0:
			b.WriteByte(',')
			line(depth + 1)
		default:
			line(depth + 1)
		}
		writeIndented(b, c, depth+1)
	}
	if len(n.Content) > 0 {
		line(depth)
	}
	b.WriteByte(shut)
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
			if bare(n.Value) {
				b.WriteByte('"')
				b.WriteString(n.Value)
				b.WriteByte('"')
				return
			}
			b.WriteString(text(n))
			return
		}
		b.WriteString(n.Value)
	}
}
