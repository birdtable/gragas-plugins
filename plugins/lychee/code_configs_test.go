package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The names lychee 0.24.2 reads by itself. Each holds the whole config, and so can name a preprocess program.
func TestManifestCodeConfigs(t *testing.T) {
	want := []string{"lychee.toml", "Cargo.toml", "pyproject.toml", "package.json"}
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
