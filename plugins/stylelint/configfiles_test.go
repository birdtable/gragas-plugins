package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestManifestNamesTheConfigsTheToolLooksFor holds the manifest's config to the names of the tool's own source, in its
// order: getDefaultSearchPlaces, src/defaults.ts of cosmiconfig v10.0.1, which lib/createStylelint.mjs of Stylelint 18.2.0 searches with.
func TestManifestNamesTheConfigsTheToolLooksFor(t *testing.T) {
	data, err := os.ReadFile("4.1.0/plugin.json")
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
	files := []string{".stylelintrc", ".stylelintrc.json", ".stylelintrc.yaml", ".stylelintrc.yml", ".stylelintrc.js", ".stylelintrc.cjs", ".stylelintrc.mjs", "stylelint.config.js", "stylelint.config.cjs", "stylelint.config.mjs"}
	beside := []string{".stylelintrc.ts", ".config/stylelintrc", ".config/stylelintrc.json", ".config/stylelintrc.yaml", ".config/stylelintrc.yml", ".config/stylelintrc.js", ".config/stylelintrc.ts", ".config/stylelintrc.cjs", ".config/stylelintrc.mjs", "stylelint.config.ts"}
	if !slices.Equal(manifest.Config.Files, files) {
		t.Errorf("config.files is %q, want %q", manifest.Config.Files, files)
	}
	if !slices.Equal(manifest.Config.Beside, beside) {
		t.Errorf("config.beside is %q, want %q", manifest.Config.Beside, beside)
	}
}
