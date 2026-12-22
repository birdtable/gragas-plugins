package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"go.yaml.in/yaml/v3"
)

// The mode the preset writes (adapter.yaml): the tool reads a path of the placed file from the module's root, not from
// the file's own folder below .gragas/.
const (
	pathModeKey = "run.relative-path-mode"
	pathMode    = "gomod"
)

// movesPaths is whether the config under n holds pathModeKey with another value than pathMode, under any spelling the
// tool takes for the key: it ignores a key's case and splits it on a dot. at is n's folded path, "" for the root.
func movesPaths(n *yaml.Node, at string) bool {
	if at == pathModeKey {
		return n.Kind != yaml.ScalarNode || n.Tag != "!!str" || n.Value != pathMode
	}
	if n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		below := strings.ToLower(n.Content[i].Value)
		if at != "" {
			below = at + "." + below
		}
		if movesPaths(n.Content[i+1], below) {
			return true
		}
	}
	return false
}

// withPathMode is the preset's file with pathModeKey written into it. The adapter's fixed lines hold a key at the top of
// the file alone, and this one is below run.
func withPathMode(preset string) (string, error) {
	merged, err := declarative.Merge([]byte(preset), []byte(`{"run":{"relative-path-mode":"`+pathMode+`"}}`), nil)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, merged, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}
