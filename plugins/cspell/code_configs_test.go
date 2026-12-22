package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

// The names cspell 10.4.0 searches for by itself. Each can run code: a script is imported, and a data file can
// import one, name reporters or turn on usePnP, which loads .pnp.cjs or .pnp.js.
func TestManifestCodeConfigs(t *testing.T) {
	want := []string{"package.json", ".cspell.json", "cspell.json", ".cSpell.json", "cSpell.json", ".cspell.jsonc", "cspell.jsonc"}
	for _, stem := range []string{".cspell.config", "cspell.config"} {
		for _, ext := range []string{"json", "jsonc", "yaml", "yml", "mjs", "cjs", "js", "toml", "mts", "ts", "cts"} {
			want = append(want, stem+"."+ext)
		}
	}
	want = append(want, ".cspell.yaml", ".cspell.yml", "cspell.yaml", "cspell.yml", ".pnp.cjs", ".pnp.js")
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
