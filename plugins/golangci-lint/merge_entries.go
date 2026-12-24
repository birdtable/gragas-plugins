package main

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	yaml "go.yaml.in/yaml/v3"
)

// withEntries is the preset's file with each entry in the place of what it holds of the entry's linter. An entry is one
// a project's own values complete, and it is written as preset writes it. Under an option that is an object on both
// sides a member takes the place of the member of its name, so what settings.yml put beside it stays.
func (p *plug) withEntries(base []byte, version string, entries []wire.PresetEntry) ([]byte, error) {
	for i, e := range entries {
		if e.Off {
			return nil, plugin.Refusedf(fmt.Sprintf("/entries/%d", i), "%s is switched off, so a project completes nothing of it", e.Key)
		}
	}
	written, err := p.Preset(wire.PresetRequest{ToolVersion: version, Entries: entries, Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}")}}}})
	if err != nil {
		return nil, err
	}
	into, err := document(base)
	if err != nil {
		return nil, plugin.Refusedf("/preset", "%v", err)
	}
	from, err := document([]byte(written.Files[0].Text))
	if err != nil {
		return nil, plugin.Refusedf("/entries", "%v", err)
	}
	linters := mappingAt(into, "linters")
	for i, e := range entries {
		if block := valueAt(from, []string{"linters", "settings", e.Key}); block != nil {
			blocks := mappingAt(linters, "settings")
			if have := child(blocks, e.Key); have == nil {
				put(blocks, e.Key, block)
			} else if key := otherKey(have, block); key != "" {
				return nil, plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "linters.settings.%s.%s is in one of the rulebook's block and the filled entry, and not in the other", e.Key, key)
			} else {
				replaceOptions(have, block)
			}
		}
		enable(linters, e.Key)
	}
	setSeverity(into, from, entries)
	// Read as the tool reads it, with or without a file of the project.
	if _, err := fold(into); err != nil {
		return nil, plugin.Refusedf("/entries", "%v", err)
	}
	var b bytes.Buffer
	writeJSON(&b, into)
	b.WriteByte('\n')
	return b.Bytes(), nil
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

// otherKey is the first key that one of the two blocks holds and the other does not, "" for none.
func otherKey(have, block *yaml.Node) string {
	for _, pair := range [][2]*yaml.Node{{have, block}, {block, have}} {
		for i := 0; i+1 < len(pair[0].Content); i += 2 {
			if key := pair[0].Content[i].Value; child(pair[1], key) == nil {
				return key
			}
		}
	}
	return ""
}

// replaceOptions writes each option of block into the linter's block have.
func replaceOptions(have, block *yaml.Node) {
	for i := 0; i+1 < len(block.Content); i += 2 {
		key, v := block.Content[i].Value, block.Content[i+1]
		if old := child(have, key); old != nil && old.Kind == yaml.MappingNode && v.Kind == yaml.MappingNode {
			for j := 0; j+1 < len(v.Content); j += 2 {
				put(old, v.Content[j].Value, v.Content[j+1])
			}
			continue
		}
		put(have, key, v)
	}
}

// enable puts the linter into linters.enable.
func enable(linters *yaml.Node, name string) {
	list := child(linters, "enable")
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		put(linters, "enable", list)
	}
	if !slices.ContainsFunc(list.Content, func(n *yaml.Node) bool { return n.Value == name }) {
		list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name})
	}
}

// setSeverity gives each entry's linter the severity the entry has: the linter leaves every row the file holds, a row
// left with no linter goes, and the rows preset writes for the entries are added.
func setSeverity(into, from *yaml.Node, entries []wire.PresetEntry) {
	theirs := child(from, "severity")
	have := child(into, "severity")
	if have == nil {
		if theirs != nil {
			put(into, "severity", theirs)
		}
		return
	}
	old := child(have, "rules")
	rows := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if old != nil {
		for _, row := range old.Content {
			if !emptied(row, entries) {
				rows.Content = append(rows.Content, row)
			}
		}
	}
	if theirs != nil {
		if add := child(theirs, "rules"); add != nil {
			rows.Content = append(rows.Content, add.Content...)
		}
	}
	if old != nil || len(rows.Content) > 0 {
		put(have, "rules", rows)
	}
}

// emptied takes the entries' linters out of a severity row, and reports whether that left it naming none.
func emptied(row *yaml.Node, entries []wire.PresetEntry) bool {
	list := child(row, "linters")
	if list == nil {
		return false
	}
	before := len(list.Content)
	list.Content = slices.DeleteFunc(list.Content, func(n *yaml.Node) bool {
		return slices.ContainsFunc(entries, func(e wire.PresetEntry) bool { return e.Key == n.Value })
	})
	return before > 0 && len(list.Content) == 0
}
