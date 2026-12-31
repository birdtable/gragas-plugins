package main

import (
	"maps"
	"slices"
	"testing"
)

// TestOneConfigOfAFolderIsJudged: of two configs in one folder ESLint reads the first in its order, unless that one
// names the other; configs of two folders are both read. The manifest names them in the same order, which is how gragas
// picks.
func TestOneConfigOfAFolderIsJudged(t *testing.T) {
	texts := map[string]string{
		"c/eslint.config.js": `export { default } from "./eslint.config.mjs";`,
		"eslint.config.js":   "// this replaces eslint.config.mjs\nexport default [];",
	}
	got := passedOver([]string{
		"eslint.config.mjs", "eslint.config.js", "a/eslint.config.ts", "b/eslint.config.cjs",
		"b/eslint.config.mts", "c/eslint.config.js", "c/eslint.config.mjs", "tsconfig.json",
	}, func(at string) string { return texts[at] })
	want := map[string]string{"eslint.config.mjs": "eslint.config.js", "b/eslint.config.mts": "b/eslint.config.cjs"}
	if !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	files, ok := manifest(t)["config"].(map[string]any)["files"].([]any)
	if !ok || !slices.EqualFunc(files, configNames, func(a any, b string) bool { return a == b }) {
		t.Errorf("config.files is %v, not %v", files, configNames)
	}
}
