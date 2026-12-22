package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The placed file is below .gragas/presets/golangci-lint/, and golangci-lint reads a path from the config's own folder
// unless the file says otherwise. So the preset says gomod: a path is read from the module's root. Risk: an exclusion
// or a depguard files row such as ^internal/a/ that matches nothing, with nothing red.
func TestThePlacedFileReadsPathsFromTheModulesRoot(t *testing.T) {
	r, err := preset(t, wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}})
	if err != nil {
		t.Fatal(err)
	}
	run, _ := parsed(t, r)["run"].(map[string]any)
	if got := run["relative-path-mode"]; got != "gomod" {
		t.Fatalf("run.relative-path-mode is %v, want gomod:\n%s", got, r.Files[0].Text)
	}
}

// A project's file cannot read paths from anywhere else, under any spelling the tool takes for the key.
func TestAProjectCannotMoveWherePathsAreReadFrom(t *testing.T) {
	for _, project := range []string{
		`{"run":{"relative-path-mode":"cfg"}}`,
		`{"Run":{"Relative-Path-Mode":"wd"}}`,
		`{"run.relative-path-mode":"gitroot"}`,
		`{"run":{"relative-path-mode":null}}`,
	} {
		_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{file("golangci.json", mergeInput(t, "preset.json"))},
			Project: []wire.File{file("golangci.json", []byte(project))}})
		var we *wire.Error
		if err == nil || !asWire(err, &we) || we.Path != "/project/0" || !strings.Contains(we.Message, "relative-path-mode") {
			t.Errorf("%s: want a refusal at /project/0 naming relative-path-mode, got %v", project, err)
		}
	}
	// Saying what the preset says is no change.
	merged(t, mergeInput(t, "preset.json"), []byte(`{"run":{"relative-path-mode":"gomod"}}`))
}
