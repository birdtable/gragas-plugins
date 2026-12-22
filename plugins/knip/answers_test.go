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

// TestManifestAnswers holds what the manifest answers for knip: it cannot extend, so the preset is placed and merged
// with the project's own file, and its config and the config files it loads are code.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"config_loads_code": true,
		"delivery":          "place",
		"extends":           false,
		"tool_versions":     toolVersions,
		"place":             []any{presetName},
		"merge":             map[string]any{"project": "project.json", "file": presetName},
		"setting":           map[string]any{"file": presetName, "argv": []any{"--config", "{file}"}},
		"provides":          []any{"plan", "entries", "findings", "preset", "merge"},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("manifest.json %s is %v, want %v", key, m[key], w)
		}
	}
}

// TestReadbackDefaults holds the manifest's list of the keys knip turns on by itself to the plugin's own.
func TestReadbackDefaults(t *testing.T) {
	var want []any
	on := settings{}.reported()
	for _, k := range sortedKeys(on) {
		if on[k] {
			want = append(want, k)
		}
	}
	preset := manifest(t)["preset"].(map[string]any)
	got := preset["readback"].(map[string]any)["defaults"]
	if !reflect.DeepEqual(got, want) {
		t.Errorf("manifest.json preset.readback.defaults is %v, want %v", got, want)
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
