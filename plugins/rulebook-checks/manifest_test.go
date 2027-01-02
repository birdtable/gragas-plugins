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

// TestManifestAnswers holds what the manifest answers: no program is started, the file is placed, and the run line names
// the checkers below the installed rulebook and holds them to the digest of the release's table.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	for member, want := range map[string]any{
		"tool_versions": toolVersions,
		"needs":         []any{"off-entries", "no-program"},
		"programs":      []any{},
		"targets":       []any{"config"},
		"delivery":      "place",
		"place":         []any{configName},
		"setting":       map[string]any{"file": configName, "argv": []any{"--config", "{file}"}},
		"build":         map[string]any{"own": "project.json", "names": []any{configName, shownName}, "inputs": []any{}, "mark": false},
		"wiring":        map[string]any{"run_line": "node node_modules/{build}/checkers/rulebook-checks/run.mjs --config " + placed + " --table {table}"},
		"resolve_from":  "node_modules",
	} {
		if !reflect.DeepEqual(m[member], want) {
			t.Errorf("plugin.json %s is %v, want %v", member, m[member], want)
		}
	}
}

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
