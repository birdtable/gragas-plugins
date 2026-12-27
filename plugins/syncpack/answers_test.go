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

// TestManifestAnswers holds what the manifest answers for syncpack: it cannot extend, so the file is built with the
// project's own in it and placed, and every read of its config is sandboxed.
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
		"setting":           map[string]any{"file": presetName, "argv": []any{"lint", "--config", "{file}"}},
		"build":             map[string]any{"names": []any{shownName, presetName}, "inputs": []any{}, "mark": false, "own": "project.json", "readback": map[string]any{"defaults": all}},
		"config":            map[string]any{"files": []any{".syncpackrc", ".syncpackrc.json"}, "beside": []any{".syncpackrc.yaml", ".syncpackrc.yml", ".syncpackrc.js", ".syncpackrc.ts", ".syncpackrc.mjs", ".syncpackrc.cjs", "syncpack.config.js", "syncpack.config.ts", "syncpack.config.mjs", "syncpack.config.cjs"}},
		"provides":          []any{"plan", "entries", "findings", "build", "compare"},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], w)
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
		t.Errorf("plugin.json wasm is %v, plugin.wasm is %s", got, want)
	}
}
