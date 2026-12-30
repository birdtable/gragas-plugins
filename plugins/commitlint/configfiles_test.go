package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestManifestNamesTheConfigsTheCodeReads holds the manifest's config.files to configNames, in its order, without
// package.json and package.yaml, which are configs only with a commitlint key.
func TestManifestNamesTheConfigsTheCodeReads(t *testing.T) {
	data, err := os.ReadFile("4.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Config struct {
			Files  []string `json:"files"`
			Beside []string `json:"beside"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	want := slices.DeleteFunc(slices.Clone(configNames), func(name string) bool {
		return name == "package.json" || name == "package.yaml"
	})
	if !slices.Equal(manifest.Config.Files, want) || len(manifest.Config.Beside) != 0 {
		t.Errorf("config.files is %q and beside %q, want %q and none", manifest.Config.Files, manifest.Config.Beside, want)
	}
}
