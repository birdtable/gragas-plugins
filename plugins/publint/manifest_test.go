package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestManifestAnswers holds what the manifest answers to what the code does.
func TestManifestAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for member, want := range map[string]any{
		"tool_versions": toolVersions,
		"targets":       []any{target},
		"provides":      []any{"plan", "entries", "build"},
		"delivery":      "place",
		"place":         []any{scriptName},
		"setting":       map[string]any{"file": scriptName, "argv": []any{"{file}"}},
		"build":         map[string]any{"own": "project.json", "names": []any{scriptName, shownName}, "inputs": []any{}, "mark": false},
	} {
		if !reflect.DeepEqual(m[member], want) {
			t.Errorf("plugin.json %s is %v, want %v", member, m[member], want)
		}
	}
}
