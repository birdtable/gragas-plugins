package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// manifest is the bundle's manifest.json, read as JSON: what the manifest says is held by value, never by its spelling.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestAstGrepAnswers holds what the manifest answers for ast-grep: it is delivered by "place", rules.yml is the one placed
// file, the setting names it at the project's ruleDirs, the merge is of project.json into rules.yml, and the install
// is the tool's own, at the one release.
// Risk: a bundle that places a file the merge does not write, or whose delivery disagrees with extends.
func TestAstGrepAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"delivery": "place",
		"extends":  false,
		"place":    []any{"rules.yml"},
		"setting":  map[string]any{"file": "rules.yml", "at": "/ruleDirs", "form": "list"},
		"merge":    map[string]any{"project": "project.json", "file": "rules.yml"},
		"wiring":   map[string]any{"install": []any{"npm", "install", "--save-dev", "--save-exact", "@ast-grep/cli@0.51.0"}},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("manifest.json %s is %v, want %v", key, m[key], w)
		}
	}
}
