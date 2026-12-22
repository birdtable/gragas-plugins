package main

import (
	"crypto/sha256"
	"encoding/hex"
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

// TestManifestAnswers holds what the manifest answers for syncpack: it cannot extend, so the preset is placed and
// merged with the project's own file, and every read of its config is sandboxed.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	var all []any
	for _, c := range codes {
		all = append(all, c)
	}
	want := map[string]any{
		"code_configs":      []any{},
		"config_loads_code": true,
		"delivery":          "place",
		"extends":           false,
		"tool_versions":     toolVersions,
		"place":             []any{presetName},
		"merge":             map[string]any{"project": "project.json", "file": presetName},
		"setting":           map[string]any{"file": presetName, "argv": []any{"lint", "--config", "{file}"}},
		"preset":            map[string]any{"path": presetName, "inputs": []any{}, "mark": false, "readback": map[string]any{"defaults": all}},
		"provides":          []any{"plan", "entries", "findings", "preset", "merge"},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("manifest.json %s is %v, want %v", key, m[key], w)
		}
	}
}

// TestManifestDigest holds the manifest's wasm digest to the committed module.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if got, want := manifest(t)["wasm"], "sha256:"+hex.EncodeToString(sum[:]); got != want {
		t.Errorf("manifest.json wasm is %v, plugin.wasm is %s", got, want)
	}
}
