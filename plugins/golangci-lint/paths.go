package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"go.yaml.in/yaml/v3"
)

// The mode the preset writes: the tool reads a path of the placed file, and writes a finding's path, from the folder it
// runs in, which is the project root, not from the file's own folder below .gragas/ or from a module's folder.
const (
	pathModeKey = "run.relative-path-mode"
	pathMode    = "wd"
)

// golangci-lint refuses a file that holds severity.rules and no severity.default, so the preset always has one. It is
// error, the level a report prints a finding at where the file has no severity block; a linter that sets a level of its
// own, as revive does, is held to error too.
const defaultSeverity = "error"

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

// withFixedKeys is the preset's file with severity.default, pathModeKey and the report caps written into it: a run of the placed file shows
// every finding, where the tool's defaults keep 50 of a linter, 3 alike and one a line. The adapter's fixed lines hold a
// key at the top of the file alone, and these are below severity, run and issues.
func withFixedKeys(preset string) (string, error) {
	merged, err := declarative.Merge([]byte(preset), []byte(`{"severity":{"default":"`+defaultSeverity+`"},"issues":{"max-issues-per-linter":0,"max-same-issues":0,"uniq-by-line":false},"run":{"relative-path-mode":"`+pathMode+`"}}`), nil)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, merged, "", "  "); err != nil {
		return "", err
	}
	return out.String(), nil
}
