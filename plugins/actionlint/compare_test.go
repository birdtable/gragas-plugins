package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareSaysTheWholeValue: an ignore line says the patterns, not their count, so that a record of it no longer
// holds once one pattern is swapped for another.
func TestCompareSaysTheWholeValue(t *testing.T) {
	got, err := Actionlint{}.Compare(wire.CompareRequest{ToolVersion: "1.7.12", Built: []wire.File{}, Results: []wire.Result{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "syntax-check", Target: "source", Severity: wire.SeverityError, Rules: []string{"supply.workflows.2"}}, Files: []string{}, Exempt: []string{}}}}},
		Own:      []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte("paths:\n  '**':\n    ignore: [second, first]\n")}}}})
	if err != nil {
		t.Fatal(err)
	}
	want := `"ignore in **: [\"first\",\"second\"]"`
	if len(got.Lines) != 1 || string(got.Lines[0].Theirs) != want {
		t.Errorf("lines %+v, want theirs %s", got.Lines, want)
	}
}
