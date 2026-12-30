package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOut: the built file cannot switch the rule off, so the answer names it, in the whole project and in one
// folder.
func TestARuleLeftOut(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "offline", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}, Value: wire.Value(`true`)}, Files: []string{}, Exempt: []string{}}
	// folders is where r is left out: nil is nowhere, empty the whole project.
	build := func(folders []string) wire.BuildResponse {
		req := wire.BuildRequest{ToolVersion: "0.24.2", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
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
	named := func(r wire.BuildResponse, folder string) bool {
		return slices.ContainsFunc(r.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && slices.Contains(n.Folders, folder) })
	}
	if r := build(nil); len(r.NotDone) != 0 {
		t.Fatalf("nothing left out: not done %+v", r.NotDone)
	}
	if r := build([]string{}); !named(r, "") || !named(r, "sub") {
		t.Errorf("left out everywhere: not done %+v", r.NotDone)
	}
	if r := build([]string{"sub"}); !named(r, "sub") || named(r, "") {
		t.Errorf("left out in a folder: not done %+v", r.NotDone)
	}
}
