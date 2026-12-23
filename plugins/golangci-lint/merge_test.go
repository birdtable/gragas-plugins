package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var updateMerge = flag.Bool("update-merge", false, "write the merge goldens from the plugin's answer; a person reads the diff")

func mergeInput(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "merge", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func file(path string, data []byte) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: data}}
}

// merged is the plugin's merge of the project's file into the preset's, as the one file it answers.
func merged(t *testing.T, preset, project []byte) []byte {
	t.Helper()
	req := wire.MergeRequest{ToolVersion: "2.15.0", Preset: []wire.File{file(".golangci.yml", preset)}}
	if project != nil {
		req.Project = []wire.File{file(".golangci.yml", project)}
	}
	resp, err := newTest(t).Merge(req)
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Merged || len(resp.Files) != 1 || resp.Files[0].Path != ".golangci.yml" {
		t.Fatalf("merge answered %+v, want one merged .golangci.yml", resp)
	}
	return []byte(resp.Files[0].Text)
}

// golden holds got to testdata/golden/<name>, written by -update-merge for a person to read.
func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join(bundle, "testdata", "golden", name)
	if *updateMerge {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s differs\n got: %s\nwant: %s", name, got, want)
	}
}

// TestMergeKeepsThePresetAndTheProjectsLines: the project's settings and run lines are added to the preset's, key by
// key, and the preset's own keys keep their order and values.
func TestMergeKeepsThePresetAndTheProjectsLines(t *testing.T) {
	golden(t, "merge.golden", merged(t, mergeInput(t, "preset.json"), mergeInput(t, "project.yml")))
}

// TestMergeAfterAnUpgradeKeepsTheProjectsLines: the next preset, with a linter more, merged with the same project
// file, keeps every line of the project's, and merging the project again changes nothing.
func TestMergeAfterAnUpgradeKeepsTheProjectsLines(t *testing.T) {
	project := mergeInput(t, "project.yml")
	first := merged(t, mergeInput(t, "preset.json"), project)
	next := merged(t, mergeInput(t, "preset-next.json"), project)
	golden(t, "merge-upgraded.golden", next)
	if again := merged(t, first, project); string(again) != string(first) {
		t.Errorf("merging the project again changed the file:\n%s\nwant\n%s", again, first)
	}
}

// TestAValueThatWeakensTheRulesIsRefused: a project that turns a linter off and empties the severity rules is refused,
// with both named. Risk: a merge that takes the rulebook's entries out and says nothing.
func TestAValueThatWeakensTheRulesIsRefused(t *testing.T) {
	_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Preset:  []wire.File{file(".golangci.yml", mergeInput(t, "preset.json"))},
		Project: []wire.File{file(".golangci.yml", mergeInput(t, "project-weakens.yml"))}})
	var we *wire.Error
	if err == nil || !asWire(err, &we) || we.Path != "/project/0" ||
		!strings.Contains(we.Message, "turns off gocritic") || !strings.Contains(we.Message, "severity.rules would lose") {
		t.Fatalf("want a refusal at /project/0 naming gocritic and the severity rule, got %v", err)
	}
}

// TestAProjectWithNoFileMergesToThePreset: no project file is the preset alone, written as the merge writes it.
func TestAProjectWithNoFileMergesToThePreset(t *testing.T) {
	golden(t, "merge-none.golden", merged(t, mergeInput(t, "preset.json"), nil))
}

// TestAProjectFileWithAnAliasIsRefused: the project's file is YAML, and one that reuses a value is refused at its place.
func TestAProjectFileWithAnAliasIsRefused(t *testing.T) {
	_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Preset:  []wire.File{file(".golangci.yml", mergeInput(t, "preset.json"))},
		Project: []wire.File{file(".golangci.yml", []byte("run:\n  build-tags: &t [a]\nissues:\n  other: *t\n"))}})
	var we *wire.Error
	if err == nil || !asWire(err, &we) || we.Path != "/project/0" {
		t.Fatalf("want a refusal at /project/0, got %v", err)
	}
}

// TestAProjectFileAtAnotherPathIsRefused: the engine sends the project's file at the path of the merge's file. At any
// other path it is refused. Risk: a merge that drops the project's lines and answers the preset alone.
func TestAProjectFileAtAnotherPathIsRefused(t *testing.T) {
	resp, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Preset:  []wire.File{file(".golangci.yml", mergeInput(t, "preset.json"))},
		Project: []wire.File{file("project.yml", mergeInput(t, "project.yml"))}})
	var we *wire.Error
	if err == nil || !asWire(err, &we) || we.Path != "/project/0" {
		t.Fatalf("want a refusal at /project/0, got %v and %+v", err, resp)
	}
}

func asWire(err error, we **wire.Error) bool { return errors.As(err, we) }
