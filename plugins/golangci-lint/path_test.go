package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The placed file is below .gragas/presets/golangci-lint/, and golangci-lint reads a path from the config's own folder
// unless the file says otherwise. So the preset says wd: a path is read from the folder the tool runs in, the project
// root. Risk: an exclusion such as ^internal/a/ that matches nothing, with nothing red.
func TestThePlacedFileReadsPathsFromTheProjectRoot(t *testing.T) {
	r, err := preset(t, wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}})
	if err != nil {
		t.Fatal(err)
	}
	run, _ := parsed(t, r)["run"].(map[string]any)
	if got := run["relative-path-mode"]; got != "wd" {
		t.Fatalf("run.relative-path-mode is %v, want wd:\n%s", got, r.Files[0].Text)
	}
}

// A project's file cannot read paths from anywhere else, under any spelling the tool takes for the key.
func TestAProjectCannotMoveWherePathsAreReadFrom(t *testing.T) {
	for _, project := range []string{
		`{"run":{"relative-path-mode":"cfg"}}`,
		`{"Run":{"Relative-Path-Mode":"gomod"}}`,
		`{"run.relative-path-mode":"gitroot"}`,
		`{"run":{"relative-path-mode":null}}`,
	} {
		_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{file(".golangci.yml", mergeInput(t, "preset.json"))},
			Project: []wire.File{file(".golangci.yml", []byte(project))}})
		var we *wire.Error
		if err == nil || !asWire(err, &we) || we.Path != "/project/0" || !strings.Contains(we.Message, "relative-path-mode") {
			t.Errorf("%s: want a refusal at /project/0 naming relative-path-mode, got %v", project, err)
		}
	}
	// Saying what the preset says is no change.
	merged(t, mergeInput(t, "preset.json"), []byte(`{"run":{"relative-path-mode":"wd"}}`))
}

// A module below the root, named by go.work, has its findings' paths from the root. A path that leaves the project, or
// is its root, is no file of it: the finding stays with the tool's message and no place, and hides no other.
func TestAFindingAtNoFileOfTheProjectKeepsItsMessage(t *testing.T) {
	// The tool on Windows can print either separator, and a path may go up and come back.
	for _, at := range []string{"svc/a.go", `svc\a.go`, "svc/b/../a.go"} {
		if r := findingsOf(t, []string{"svc/a.go"}, ran(0, 1, "", [2]string{"errcheck", at})); !r.Ran || len(r.Findings) != 1 || r.Findings[0].Path != "svc/a.go" {
			t.Errorf("%s: %+v", at, r)
		}
	}
	for _, at := range []string{"../a.go", "svc/../../a.go", "..", ".", "/elsewhere/a.go", `..\a.go`, `svc\..\..\a.go`, `C:\work\a.go`} {
		r := findingsOf(t, []string{"svc/a.go"}, ran(0, 1, "", [2]string{"errcheck", at}, [2]string{"errcheck", "svc/a.go"}))
		if !r.Ran || len(r.Findings) != 2 || r.Findings[0].Path != "" || r.Findings[0].Line != 0 || r.Findings[0].Message != "m"+unplaced || r.Findings[1].Path != "svc/a.go" {
			t.Errorf("%s: %+v", at, r)
		}
		// Type errors alone still did not run, in the tool's words and with no such path.
		if r := findingsOf(t, []string{"svc/a.go"}, ran(0, 1, "", [2]string{"typecheck", at})); r.Ran || r.Why != "typecheck: m"+unplaced {
			t.Errorf("typecheck %s: %+v", at, r)
		}
	}
}
