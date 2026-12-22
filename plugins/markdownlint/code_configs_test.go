package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The names markdownlint-cli2 0.24.0 reads by itself that can run code: its scripts, and its two data options files,
// which name modules to import. A .markdownlint.{jsonc,json,yaml,yml} file holds rule settings only.
func TestManifestCodeConfigs(t *testing.T) {
	want := []string{".markdownlint-cli2.jsonc", ".markdownlint-cli2.yaml", ".markdownlint-cli2.cjs",
		".markdownlint-cli2.mjs", ".markdownlint.cjs", ".markdownlint.mjs"}
	var m struct {
		CodeConfigs []string `json:"code_configs"`
	}
	if err := json.Unmarshal(read(t, bundle, "manifest.json"), &m); err != nil {
		t.Fatalf("manifest.json is not JSON: %v", err)
	}
	if !reflect.DeepEqual(m.CodeConfigs, want) {
		t.Errorf("code_configs is %q, want %q", m.CodeConfigs, want)
	}
}
