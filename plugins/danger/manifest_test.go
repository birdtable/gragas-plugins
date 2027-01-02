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
		"provides":      []any{"plan", "entries", "findings", "build"},
		"delivery":      "place",
		"place":         []any{configName, rulesName, scriptName},
		"setting":       map[string]any{"file": scriptName, "argv": []any{"{file}"}},
		"build":         map[string]any{"own": "project.json", "names": []any{configName, shownName, rulesName, scriptName}, "inputs": []any{}, "mark": false},
		"resolve_from":  "node_modules",
	} {
		if !reflect.DeepEqual(m[member], want) {
			t.Errorf("plugin.json %s is %v, want %v", member, m[member], want)
		}
	}
	programs, ok := m["programs"].([]any)
	if !ok || len(programs) != 2 {
		t.Fatalf("plugin.json programs is %v", m["programs"])
	}
	if got, ok := programs[0].(map[string]any); !ok || got["id"] != program || got["versions"] != toolVersions {
		t.Errorf("the program is %v, want %s at %s", programs[0], program, toolVersions)
	}
	// git is found where the person names it: it has no place in the project.
	if got, ok := programs[1].(map[string]any); !ok || got["id"] != gitProgram || got["path"] != nil || got["manifest"] != nil {
		t.Errorf("the second program is %v, want %s with no place", programs[1], gitProgram)
	}
}
