package main

import (
	"bytes"
	"fmt"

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
	added := false
	for _, e := range entries {
		if block := valueAt(from, []string{"linters", "settings", e.Key}); block != nil {
			replaceOptions(mappingAt(mappingAt(linters, "settings"), e.Key), block)
		}
		if enable(linters, e.Key) {
			added = true
		}
	}
	if added {
		addSeverity(into, from)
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

// enable puts the linter into linters.enable, and reports whether it was not there.
func enable(linters *yaml.Node, name string) bool {
	list := child(linters, "enable")
	if list == nil {
		list = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		put(linters, "enable", list)
	}
	for _, e := range list.Content {
		if e.Value == name {
			return false
		}
	}
	list.Content = append(list.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name})
	return true
}

// addSeverity gives the file the severity rows of the entries: a linter that was not on has none yet.
func addSeverity(into, from *yaml.Node) {
	theirs := child(from, "severity")
	if theirs == nil {
		return
	}
	have := child(into, "severity")
	if have == nil {
		put(into, "severity", theirs)
		return
	}
	rows := child(theirs, "rules")
	if rows == nil {
		return
	}
	if old := child(have, "rules"); old != nil {
		old.Content = append(old.Content, rows.Content...)
		return
	}
	put(have, "rules", rows)
}
