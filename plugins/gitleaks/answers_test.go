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
// which the setting hands the tool by --config), it does not extend, and it prints its install line. Risk: a flipped
// delivery with no place list behind it, or a setting that names a file the preset op does not write.
func TestGitleaksAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"delivery": "place",
		"extends":  false,
		// false: gitleaks loads no code from its config.
		"config_loads_code": false,
		"place":             []any{"gitleaks.toml"},
		"setting":           map[string]any{"file": "gitleaks.toml", "argv": []any{"--config", "{file}"}},
		"preset":            map[string]any{"path": "gitleaks.toml", "inputs": []any{}, "mark": true},
		"provides":          []any{"plan", "entries", "findings", "preset"},
		"wiring": map[string]any{"run_line": "gitleaks git --pre-commit --staged --redact --config .gragas/presets/gitleaks/gitleaks.toml",
			"run_line_all": "gitleaks git --redact --config .gragas/presets/gitleaks/gitleaks.toml",
			"install": []any{"go", "install", "-tags=gore2regex",
				"-ldflags=-X=github.com/zricethezav/gitleaks/v8/version.Version=8.30.1", "github.com/zricethezav/gitleaks/v8@v8.30.1"}},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], w)
		}
	}
}
