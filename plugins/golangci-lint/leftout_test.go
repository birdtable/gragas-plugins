package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOut: left out in the whole project, the built files have the rule off; left out in one folder,
// the linter excludes the folder.
func TestARuleLeftOut(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	// folders is where r is left out: nil is nowhere, empty the whole project.
	build := func(folders []string) wire.BuildResponse {
		req := wire.BuildRequest{ToolVersion: "2.15.0", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}, {Folder: "sub", Tags: []string{}, Entries: []wire.BuildEntry{e}}},
			Own:      []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
		if folders != nil {
			req.LeftOut = []wire.RuleLeftOut{{Rule: "r", Folders: folders}}
		}
		req.Inputs = []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}
		r, err := p.Build(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	has := func(r wire.BuildResponse, text string) bool {
		return slices.ContainsFunc(r.Files, func(f wire.BuiltFile) bool { return strings.Contains(f.Text, text) })
	}
	on := func(r wire.BuildResponse) bool { return !has(r, `"disable"`) && has(r, `"errcheck"`) }
	if r := build(nil); !on(r) || len(r.NotDone) != 0 {
		t.Fatalf("nothing left out: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{}); on(r) || len(r.NotDone) != 0 {
		t.Errorf("left out everywhere: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{"sub"}); !has(r, `"path": "^(?:sub/.*)$"`) || len(r.NotDone) != 0 {
		t.Errorf("left out in a folder: %+v", r)
	}
}
