package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func mergeFilled(t *testing.T, preset string, entries ...wire.PresetEntry) (string, error) {
	t.Helper()
	r, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0", Entries: entries,
		Preset: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(preset)}}}})
	if err != nil {
		return "", err
	}
	return r.Files[0].Text, nil
}

func filled(key, options string) wire.PresetEntry {
	return wire.PresetEntry{Key: key, Target: "source", Options: wire.Value(options), Severity: "error", Rules: []string{"a.b.1"}}
}

// TestMergeWritesAnEntryInThePlaceOfItsKey: the list of the entry's name takes that name's place, a list beside it
// stays, and a linter the preset does not run is put on.
func TestMergeWritesAnEntryInThePlaceOfItsKey(t *testing.T) {
	preset := `{"version":"2","linters":{"default":"none","enable":["depguard"],"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"old","desc":"d"}]},"other":{"deny":[{"pkg":"kept","desc":"d"}]}}}}}}`
	got, err := mergeFilled(t, preset, filled("depguard", `{"rules":{"main":{"deny":[{"pkg":"new","desc":"d"}]}}}`), filled("errcheck", ""))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"new"`, `"kept"`, `"errcheck"`} {
		if !strings.Contains(got, want) {
			t.Errorf("the file holds no %s:\n%s", want, got)
		}
	}
	if strings.Contains(got, `"old"`) {
		t.Errorf("the list the entry replaces is still there:\n%s", got)
	}
}

func TestMergeRefusesAnEntryItCannotWrite(t *testing.T) {
	off := filled("errcheck", "")
	off.Off, off.Severity = true, ""
	for path, e := range map[string]wire.PresetEntry{"/entries/0": off, "/entries/0/key": filled("nosuch", "")} {
		_, err := mergeFilled(t, `{"version":"2"}`, e)
		var we *wire.Error
		if !errors.As(err, &we) || we.Path != path {
			t.Errorf("got %v, want a refusal at %s", err, path)
		}
	}
}

// TestAProjectCannotWeakenAFilledEntry: what an entry wrote is the rulebook's, as the rest of the preset is.
func TestAProjectCannotWeakenAFilledEntry(t *testing.T) {
	_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Entries: []wire.PresetEntry{filled("errcheck", `{"check-blank":true}`)},
		Preset:  []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(`{"version":"2"}`)}}},
		Project: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(`{"linters":{"settings":{"errcheck":{"check-blank":false}}}}`)}}}})
	if err == nil || !strings.Contains(err.Error(), "check-blank") {
		t.Errorf("got %v, want a refusal that names check-blank", err)
	}
}
