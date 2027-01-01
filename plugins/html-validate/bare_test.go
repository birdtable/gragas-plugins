package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareGivesAnotherNumberAsTheValue: html-validate's rules take options and no value, so where they alone differ,
// each side is the options, which is what a project can keep; where severity differs too, both sides stay whole.
// Risk: a project is never offered to keep its own number.
func TestCompareGivesAnotherNumberAsTheValue(t *testing.T) {
	print := `{"rules":{"long-title":["error",{"maxlength":90}],"heading-level":["warn",{"minInitialRank":"h2"}],"attr-case":"off"}}`
	out, err := HTMLValidate{}.Compare(wire.CompareRequest{
		ToolVersion: "11.29.0",
		Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{
			preset("long-title", `{"maxlength":70}`, "number"),
			preset("heading-level", `{"minInitialRank":"h1"}`, "severity-too"),
		}}},
		Own:     []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Results: []wire.Result{ran(0, print, "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict)+" "+string(l.Ours)+" "+string(l.Theirs))
	}
	want := []string{
		`number weaker {"maxlength":70} {"maxlength":90}`,
		`severity-too weaker {"options":{"minInitialRank":"h1"},"severity":"error"} {"options":{"minInitialRank":"h2"},"severity":"warning"}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
