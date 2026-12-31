package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestManifestNamesTheConfigsActionlintReads holds the manifest's config.files to the names actionlint 1.7.12 reads by
// itself, in its order: the first that exists is the one it loads (config.go, loadRepoConfig). An actionlint.yaml at
// the root is not one of them.
func TestManifestNamesTheConfigsActionlintReads(t *testing.T) {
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
	// actionlint takes these from the repository's root too, whatever folder of it the project is.
	if !m.Config.AtRepository || !slices.Contains(m.Needs, "config-at-repository") {
		t.Errorf("config.at_repository is %v and needs is %q, want true and config-at-repository", m.Config.AtRepository, m.Needs)
	}
	want := []string{".github/actionlint.yaml", ".github/actionlint.yml"}
	if !slices.Equal(m.Config.Files, want) {
		t.Fatalf("config.files is %q, want %q", m.Config.Files, want)
	}
	for _, name := range want {
		if _, _, err := readConfig([]wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte("paths: {}\n")}}}); err != nil {
			t.Errorf("the plugin does not read %s: %v", name, err)
		}
	}
}
