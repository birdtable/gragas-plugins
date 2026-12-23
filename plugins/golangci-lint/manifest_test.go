package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/contract"
)

// bundle is the version of the bundle this source builds, plugins/golangci-lint/<bundle>/: the newest folder. A
// released folder never changes (gate/ledger.sh), so a change to the plugin is the next version's folder, and the
// tests of the module read that one.
const bundle = "5.0.0"

// TestTheAdapterAndTheManifestAreTheBundlesVersion: the adapter the plugin embeds and the manifest beside the .wasm both
// say the version of the folder. Risk: a folder whose plugin calls itself another version.
func TestTheAdapterAndTheManifestAreTheBundlesVersion(t *testing.T) {
	for _, f := range []string{"adapter.yaml", filepath.Join(bundle, "manifest.json")} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Version string `yaml:"version" json:"version"`
		}
		if err := yaml.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Version != bundle {
			t.Errorf("%s says version %q, and the bundle is %s", f, m.Version, bundle)
		}
	}
}

// TestManifestIsTheSchemasShape holds manifest.json to the manifest schema's tool shape: every required key is there
// and no other key is (the schema is strict). The full check of the file is `gragas plugin test`'s.
func TestManifestIsTheSchemasShape(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs struct {
			Tool struct {
				Required   []string       `json:"required"`
				Properties map[string]any `json:"properties"`
			} `json:"tool"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(contract.Manifest(), &doc); err != nil {
		t.Fatal(err)
	}
	schema := doc.Defs.Tool
	for _, k := range schema.Required {
		if _, ok := m[k]; !ok {
			t.Errorf("manifest.json has no %s", k)
		}
	}
	for k := range m {
		// The pinned gragas knows code_configs; the SDK's schema does not yet. This exception stays until go.mod
		// requires an SDK version whose schema has the key, and goes in the change that requires it.
		if _, ok := schema.Properties[k]; !ok && k != "code_configs" {
			t.Errorf("manifest.json has the key %s, which the manifest schema does not know", k)
		}
	}
	// gragas keeps no cache of the tool's between runs: a cache filled while the config was named golangci.json answers
	// with no findings under golangci.yml, so no variable may name one that outlives a step.
	if _, ok := m["cache_vars"]; ok {
		t.Errorf("manifest.json has cache_vars: %v", m["cache_vars"])
	}
	if m["tool"] != "golangci-lint" || !slices.Equal(toStrings(m["provides"]), []string{"plan", "entries", "findings", "rank", "preset", "merge"}) {
		t.Errorf("tool or provides: %v %v", m["tool"], m["provides"])
	}
}

func toStrings(v any) []string {
	var out []string
	for _, e := range v.([]any) {
		out = append(out, e.(string))
	}
	return out
}
