package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestOnlyThePlacedFolderIsLeftUnused: the one ignoreIssues the allowlist takes is the one build writes.
func TestOnlyThePlacedFolderIsLeftUnused(t *testing.T) {
	const written = `{"ignoreIssues":{".gragas/presets/**":["files"]}}`
	s, err := read("/config/0/data/text", "knip.json", []byte(written))
	if err != nil || s.narrows != nil {
		t.Errorf("the value build writes: %v, narrowed by %s", err, s.narrows)
	}
	for name, config := range map[string]string{
		"another folder":    `{"ignoreIssues":{"src/**":["files"]}}`,
		"another type":      `{"ignoreIssues":{".gragas/presets/**":["exports"]}}`,
		"a type more":       `{"ignoreIssues":{".gragas/presets/**":["files","exports"]}}`,
		"a folder more":     `{"ignoreIssues":{".gragas/presets/**":["files"],"src/**":["files"]}}`,
		"nothing":           `{"ignoreIssues":{}}`,
		"not a mapping":     `{"ignoreIssues":[".gragas/presets/**"]}`,
		"in a workspace":    `{"workspaces":{"web":` + written + `}}`,
		"ignoreFiles stays": `{"ignoreFiles":[".gragas/presets/**"]}`,
	} {
		if _, err := read("/config/0/data/text", "knip.json", []byte(config)); err == nil || !strings.Contains(err.Error(), "ignore") {
			t.Errorf("%s: want a refusal naming the key, got %v", name, err)
		}
	}
	// A project's own file is held to the same list, and its build keeps the value.
	if _, _, err := withOwn([]byte("{}\n"), []wire.File{{Path: "project.json", Data: wire.Bytes{Data: []byte(`{"ignoreIssues":{"src/**":["files"]}}`)}}}); err == nil {
		t.Error("project.json with another folder is taken")
	}
}
