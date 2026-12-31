package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestManifestNamesTheConfigsTheToolLooksFor holds the manifest's config to the names of the tool's own source, in its
// order: FLAT_CONFIG_FILENAMES, lib/config/config-loader.js of ESLint v10.13.0.
func TestManifestNamesTheConfigsTheToolLooksFor(t *testing.T) {
	data, err := os.ReadFile("5.2.0/plugin.json")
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
	files := []string{"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts", "eslint.config.mts", "eslint.config.cts"}
	beside := []string(nil)
	if !slices.Equal(manifest.Config.Files, files) {
		t.Errorf("config.files is %q, want %q", manifest.Config.Files, files)
	}
	if !slices.Equal(manifest.Config.Beside, beside) {
		t.Errorf("config.beside is %q, want %q", manifest.Config.Beside, beside)
	}
}
