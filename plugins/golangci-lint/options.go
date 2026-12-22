package main

import (
	"encoding/json"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// settingsBlocks is each block under linters.settings of a config, by its lower-case name, written as the tool reads
// it: every key lower-cased and a dotted key as the nested one. So two configs that say the same hold the same bytes,
// and a row one of them lost is a difference. A block that is null has no options.
func settingsBlocks(root *yaml.Node) (map[string]wire.Value, error) {
	tree := map[string]any{}
	if err := readInto(tree, root); err != nil {
		return nil, err
	}
	linters, _ := tree["linters"].(map[string]any)
	settings, _ := linters["settings"].(map[string]any)
	out := map[string]wire.Value{}
	for name, block := range settings {
		if block == nil {
			continue
		}
		b, err := json.Marshal(block)
		if err != nil {
			return nil, err
		}
		out[name] = b
	}
	return out, nil
}

// readInto puts the members of the mapping m into tree, each dotted key as the mappings it names.
func readInto(tree map[string]any, m *yaml.Node) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		segs, err := keySegments(m.Content[i].Value)
		if err != nil {
			return err
		}
		at := tree
		for _, s := range segs[:len(segs)-1] {
			at = below(at, s)
		}
		last, v := segs[len(segs)-1], m.Content[i+1]
		if v.Kind == yaml.MappingNode {
			if err := readInto(below(at, last), v); err != nil {
				return err
			}
			continue
		}
		if at[last], err = read(v); err != nil {
			return err
		}
	}
	return nil
}

// below is the mapping of tree at key, made where there is none.
func below(tree map[string]any, key string) map[string]any {
	m, ok := tree[key].(map[string]any)
	if !ok {
		m = map[string]any{}
		tree[key] = m
	}
	return m
}

// read is a value of the config. The keys of a mapping in a list are lower-cased, and not split.
func read(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.SequenceNode:
		out := []any{}
		for _, c := range n.Content {
			v, err := read(c)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		out := map[string]any{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			v, err := read(n.Content[i+1])
			if err != nil {
				return nil, err
			}
			out[strings.ToLower(n.Content[i].Value)] = v
		}
		return out, nil
	}
	var v any
	err := n.Decode(&v)
	return v, err
}
