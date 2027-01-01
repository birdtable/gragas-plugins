package main

import (
	"encoding/json"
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

// TestOfferedOptionsBuild: what compare offers a project to keep, build takes. Where the project sets aria or elements,
// the options hold what is no rule's option, so the line stays whole. Risk: a project that answers with what it was
// offered has html-validate's whole build refused.
func TestOfferedOptionsBuild(t *testing.T) {
	entry := preset("long-title", `{"maxlength":70}`, "r.title")
	for _, c := range []struct {
		name, whole string
		offered     bool
	}{
		{"the number alone", ``, true},
		{"aria", `"aria":"1.3",`, false},
		{"elements", `"elements":["html5",{"my-el":{"flow":true}}],`, false},
	} {
		out, err := HTMLValidate{}.Compare(wire.CompareRequest{
			ToolVersion: "11.29.0",
			Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Own:         []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
			Results:     []wire.Result{ran(0, `{`+c.whole+`"rules":{"long-title":["error",{"maxlength":90}]}}`, "")},
		})
		if err != nil || len(out.Lines) != 1 {
			t.Fatalf("%s: %+v, %v", c.name, out, err)
		}
		var theirs map[string]json.RawMessage
		if err := json.Unmarshal(out.Lines[0].Theirs, &theirs); err != nil {
			t.Fatal(err)
		}
		// a line left whole holds severity and options, and no value is taken from it
		if offered := theirs["severity"] == nil; offered != c.offered {
			t.Errorf("%s: offered %s", c.name, out.Lines[0].Theirs)
		} else if !offered {
			continue
		}
		req := asking(entry.PresetEntry)
		req.Changed = []wire.RuleChange{{Rule: "r.title", Key: "long-title", Target: "source", Value: out.Lines[0].Theirs, Folders: []string{}}}
		if _, err := (HTMLValidate{}).Build(req); err != nil {
			t.Errorf("%s: build refuses %s: %v", c.name, out.Lines[0].Theirs, err)
		}
	}
}
