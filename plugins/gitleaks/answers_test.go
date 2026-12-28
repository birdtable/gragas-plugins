package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// manifest is the bundle's plugin.json, read as JSON: what the manifest says is held by value, never by its spelling.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestGitleaksAnswers holds what the manifest answers for gitleaks: it is delivered by "place" (one file, gitleaks.toml,
// which the project's config extends by path), and it prints its install line. Risk: a flipped
// delivery with no place list behind it, or a setting that names a file build does not write.
func TestGitleaksAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"delivery": "place",
		"extends":  true,
		// false: gitleaks loads no code from its config.
		"config_loads_code": false,
		"place":             []any{"gitleaks.toml"},
		"setting":           map[string]any{"file": "gitleaks.toml", "at": "/extend/path", "form": "string"},
		"build":             map[string]any{"names": []any{"gitleaks.toml", "shown.json"}, "inputs": []any{}, "mark": true},
		"provides":          []any{"plan", "entries", "findings", "build", "compare"},
		"wiring": map[string]any{"run_line": "gitleaks git --pre-commit --staged --redact",
			"install": []any{"go", "install", "-tags=gore2regex",
				"-ldflags=-X=github.com/zricethezav/gitleaks/v8/version.Version=8.30.1", "github.com/zricethezav/gitleaks/v8@v8.30.1"}},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], w)
		}
	}
}
