package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOut: left out in the whole project, the built files have the rule off; left out in one folder,
// the block ignores the folder.
func TestARuleLeftOut(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "complexity", Target: "source", Severity: wire.SeverityError, Value: wire.Value(`20`), Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	// folders is where r is left out: nil is nowhere, empty the whole project.
	build := func(folders []string) wire.BuildResponse {
		req := wire.BuildRequest{ToolVersion: "10.16.0", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}, {Folder: "sub", Tags: []string{}, Entries: []wire.BuildEntry{e}}},
			Own:      []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
		if folders != nil {
			req.LeftOut = []wire.RuleLeftOut{{Rule: "r", Folders: folders}}
		}
		r, err := p.Build(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	has := func(r wire.BuildResponse, text string) bool {
		return slices.ContainsFunc(r.Files, func(f wire.BuiltFile) bool { return strings.Contains(f.Text, text) })
	}
	count := func(r wire.BuildResponse) (n int) {
		for _, f := range r.Files {
			n += strings.Count(f.Text, `"complexity"`)
		}
		return n
	}
	on := func(r wire.BuildResponse) bool { return has(r, `"complexity"`) }
	if r := build(nil); count(r) != 2 || len(r.NotDone) != 0 {
		t.Fatalf("nothing left out: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{}); on(r) || len(r.NotDone) != 0 {
		t.Errorf("left out everywhere: on %v, not done %+v", on(r), r.NotDone)
	}
	// The root's block alone keeps the rule: sub has a block of its own only while the rule is on there.
	if r := build([]string{"sub"}); count(r) != 1 || !has(r, "\"ignores\": [\n      \"sub/**\"\n    ],\n    \"rules\": {\n      \"complexity\"") || len(r.NotDone) != 0 {
		t.Errorf("left out in a folder: %+v", r)
	}
}
