package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// settingsBlocks is each block under linters.settings of a config, by its lower-case name, written as the tool reads
// it: every key lower-cased and a dotted key as the nested one. So two configs that say the same hold the same bytes,
// and a row one of them lost is a difference. A block that is null has no options.
// A key written as a mapping in one place and as another value in another is refused.
//
// The second answer is the keys that are entries of their own: the exclusions of the linters and the formatters, and
// run.go.
func settingsBlocks(root *yaml.Node) (blocks, exclusions map[string]wire.Value, err error) {
	tree := map[string]any{}
	if err := readInto(tree, root); err != nil {
		return nil, nil, err
	}
	linters, _ := tree["linters"].(map[string]any)
	settings, _ := linters["settings"].(map[string]any)
	out, excluded := map[string]wire.Value{}, map[string]wire.Value{}
	formatters, _ := tree["formatters"].(map[string]any)
	for _, of := range []struct {
		at    string
		block map[string]any
		names []string
	}{
		{"linters.exclusions.", linters, []string{"generated", "paths", "paths-except", "presets", "rules"}},
		{"formatters.exclusions.", formatters, []string{"generated", "paths"}},
	} {
		rows, _ := of.block["exclusions"].(map[string]any)
		for _, name := range of.names {
			if rows[name] == nil {
				continue
			}
			if excluded[of.at+name], err = json.Marshal(rows[name]); err != nil {
				return nil, nil, err
			}
		}
	}
	// run.go decides what some linters check, so it shows beside them.
	run, _ := tree["run"].(map[string]any)
	if run["go"] != nil {
		if excluded["run.go"], err = json.Marshal(run["go"]); err != nil {
			return nil, nil, err
		}
	}
	for name, block := range settings {
		if block == nil {
			continue
		}
		b, err := json.Marshal(block)
		if err != nil {
			return nil, nil, err
		}
		out[name] = b
	}
	return out, excluded, nil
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
			if at, err = below(at, s); err != nil {
				return err
			}
		}
		last, v := segs[len(segs)-1], m.Content[i+1]
		if v.Kind == yaml.MappingNode {
			inner, err := below(at, last)
			if err != nil {
				return err
			}
			if err := readInto(inner, v); err != nil {
				return err
			}
			continue
		}
		if _, ok := at[last]; ok {
			return twoShapes(last)
		}
		if at[last], err = read(v); err != nil {
			return err
		}
	}
	return nil
}

// below is the mapping of tree at key, made where there is none.
func below(tree map[string]any, key string) (map[string]any, error) {
	v, ok := tree[key]
	if !ok {
		v = map[string]any{}
		tree[key] = v
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, twoShapes(key)
	}
	return m, nil
}

func twoShapes(key string) error {
	return fmt.Errorf("the key %s is written as a mapping in one place and as another value in another", key)
}

// read is a value of the config. The keys of a mapping in a list are lower-cased, and not split; two that differ by case
// alone are one key to the tool, and are refused.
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
			key := strings.ToLower(n.Content[i].Value)
			if _, ok := out[key]; ok {
				return nil, fmt.Errorf("a row writes the key %s twice, and the tool ignores its case", key)
			}
			out[key] = v
		}
		return out, nil
	}
	// A string is its own value, with no decoder made for it.
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" {
		return n.Value, nil
	}
	var v any
	err := n.Decode(&v)
	return v, err
}
