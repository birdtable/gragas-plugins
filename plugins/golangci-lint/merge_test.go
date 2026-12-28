package main

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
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

// own is build's merge of the project's file into the preset's.
func own(t *testing.T, preset, project []byte) ([]byte, error) {
	t.Helper()
	root, err := document(preset)
	if err != nil {
		t.Fatal(err)
	}
	if root, err = withOwn(root, []wire.File{file(mergeFile, project)}); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	writeJSON(&b, root)
	b.WriteByte('\n')
	return b.Bytes(), nil
}

// merged is own where the file is taken.
func merged(t *testing.T, preset, project []byte) []byte {
	t.Helper()
	b, err := own(t, preset, project)
	if err != nil {
		t.Fatal(err)
	}
	return b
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

// TestAProjectFileWithAnAliasIsRefused: the project's file is YAML, and one that reuses a value is refused at its place.
func TestAProjectFileWithAnAliasIsRefused(t *testing.T) {
	_, err := own(t, mergeInput(t, "preset.json"), []byte("run:\n  build-tags: &t [a]\nissues:\n  other: *t\n"))
	var we *wire.Error
	if err == nil || !asWire(err, &we) || we.Path != "/own/0" {
		t.Fatalf("want a refusal at /own/0, got %v", err)
	}
}

func asWire(err error, we **wire.Error) bool { return errors.As(err, we) }

// TestTwoOfAProjectsOwnFilesAreRefused: the lines are one file, so no built file is laid over twice.
func TestTwoOfAProjectsOwnFilesAreRefused(t *testing.T) {
	two := []wire.File{file(mergeFile, []byte("run:\n  tests: true\n")), file(mergeFile, []byte("run:\n  tests: false\n"))}
	root, err := document(mergeInput(t, "preset.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = withOwn(root, two)
	var we *wire.Error
	if err == nil || !asWire(err, &we) || we.Path != "/own/1" {
		t.Fatalf("want a refusal at /own/1, got %v", err)
	}
}
