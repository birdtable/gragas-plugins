package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestManifestNamesTheConfigsTheToolLooksFor holds the manifest's config to the names of the tool's own source, in its
// order: findConfigurationFiles, src/config/loaders/file-system.ts, and FLAT_CONFIG_FILES, src/flat-config/find-flat-config-file.nodejs.ts, of html-validate v11.29.0.
func TestManifestNamesTheConfigsTheToolLooksFor(t *testing.T) {
	data, err := os.ReadFile("4.0.1/plugin.json")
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
	files := []string{".htmlvalidate.json", ".htmlvalidate.mjs", ".htmlvalidate.cjs", ".htmlvalidate.js"}
	beside := []string{"html-validate.config.mjs", "html-validate.config.cjs", "html-validate.config.js", "html-validate.config.mts", "html-validate.config.cts", "html-validate.config.ts"}
	if !slices.Equal(manifest.Config.Files, files) {
		t.Errorf("config.files is %q, want %q", manifest.Config.Files, files)
	}
	if !slices.Equal(manifest.Config.Beside, beside) {
		t.Errorf("config.beside is %q, want %q", manifest.Config.Beside, beside)
	}
}
