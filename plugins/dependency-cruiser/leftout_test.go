package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOut: left out in the whole project, the built file has the rule off; left out in one folder, it stays on
// and the answer names it for that folder.
func TestARuleLeftOut(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "no-circular", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}, Value: wire.Value(`{"circular":true}`), Options: wire.Value(`{"path":"^src"}`)}, Files: []string{}, Exempt: []string{}}
	// folders is where r is left out: nil is nowhere, empty the whole project.
	build := func(folders []string) wire.BuildResponse {
		req := wire.BuildRequest{ToolVersion: "18.9.0", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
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
	on := func(r wire.BuildResponse) bool {
		return strings.Contains(r.Files[0].Text, `"name": "no-circular"`)
	}
	named := func(r wire.BuildResponse, folder string) bool {
		return slices.ContainsFunc(r.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && slices.Contains(n.Folders, folder) })
	}
	if r := build(nil); !on(r) || len(r.NotDone) != 0 {
		t.Fatalf("nothing left out: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{}); on(r) || len(r.NotDone) != 0 {
		t.Errorf("left out everywhere: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{"sub"}); !on(r) || !named(r, "sub") {
		t.Errorf("left out in a folder: on %v, not done %+v", on(r), r.NotDone)
	}
}
