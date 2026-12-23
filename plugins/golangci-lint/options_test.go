package main

import (
	"maps"
	"slices"
	"testing"
)

// TestEveryExclusionIsAnEntry: what a config excludes, of a linter or a formatter, shows in the config's entries, and
// so does run.go.
func TestEveryExclusionIsAnEntry(t *testing.T) {
	root, err := document([]byte("run:\n  go: \"1.24\"\nlinters:\n  exclusions:\n    generated: lax\n    paths: [a]\n    paths-except: [b]\n    presets: [comments]\n    rules: [{path: c, linters: [errcheck]}]\n    warn-unused: true\nFormatters:\n  Exclusions:\n    generated: lax\n    paths: [d]\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, excluded, err := settingsBlocks(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"formatters.exclusions.generated", "formatters.exclusions.paths",
		"linters.exclusions.generated", "linters.exclusions.paths", "linters.exclusions.paths-except",
		"linters.exclusions.presets", "linters.exclusions.rules", "run.go",
	}
	if got := slices.Sorted(maps.Keys(excluded)); !slices.Equal(got, want) {
		t.Fatalf("the exclusions that are entries: %q, want %q", got, want)
	}
}
