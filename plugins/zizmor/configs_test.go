package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestManifestNamesTheConfigsZizmorReads holds the manifest's config.files to the names zizmor 1.32.0 reads by itself,
// in its order: the first that is a file is the one it loads (crates/zizmor/src/config/mod.rs, CONFIG_CANDIDATES).
func TestManifestNamesTheConfigsZizmorReads(t *testing.T) {
	data, err := os.ReadFile(bundle + "/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Needs  []string `json:"needs"`
		Config struct {
			Files        []string `json:"files"`
			AtRepository bool     `json:"at_repository"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	// zizmor takes these from the repository's root too, whatever folder of it the project is.
	if !m.Config.AtRepository || !slices.Contains(m.Needs, "config-at-repository") {
		t.Errorf("config.at_repository is %v and needs is %q, want true and config-at-repository", m.Config.AtRepository, m.Needs)
	}
	want := []string{".github/zizmor.yml", ".github/zizmor.yaml", "zizmor.yml", "zizmor.yaml"}
	if !slices.Equal(m.Config.Files, want) {
		t.Fatalf("config.files is %q, want %q", m.Config.Files, want)
	}
	for _, name := range want {
		if _, _, err := readConfig([]wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte("rules: {}\n")}}}); err != nil {
			t.Errorf("the plugin does not read %s: %v", name, err)
		}
	}
}
