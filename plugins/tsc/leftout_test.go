package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOut: left out in the whole project, the built files have the rule off; left out in one folder,
// the folder's own tsconfig has it off and the answer names what stays.
func TestARuleLeftOut(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "noUnusedLocals", Target: "source", Severity: wire.SeverityError, Value: wire.Value(`true`), Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	// folders is where r is left out: nil is nowhere, empty the whole project.
	build := func(folders []string) wire.BuildResponse {
		req := wire.BuildRequest{ToolVersion: "6.0.3", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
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
	has := func(r wire.BuildResponse, text string) bool {
		return slices.ContainsFunc(r.Files, func(f wire.BuiltFile) bool { return strings.Contains(f.Text, text) })
	}
	on := func(r wire.BuildResponse) bool { return has(r, `"noUnusedLocals": true`) }
	if r := build(nil); !on(r) || len(r.NotDone) != 0 {
		t.Fatalf("nothing left out: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{}); on(r) || len(r.NotDone) != 0 {
		t.Errorf("left out everywhere: on %v, not done %+v", on(r), r.NotDone)
	}
	if r := build([]string{"sub"}); !has(r, `"noUnusedLocals": false`) || !named(r, "sub") {
		t.Errorf("left out in a folder: %+v", r)
	}
}

// TestAlwaysStrictLeftOutIsNotSetFalse: TypeScript 6 takes alwaysStrict false as deprecated, so no built file says it,
// alone or beside strict.
func TestAlwaysStrictLeftOutIsNotSetFalse(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(`true`), Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	}
	for name, entries := range map[string][]wire.BuildEntry{
		"alone":         {entry("alwaysStrict", "r")},
		"beside strict": {entry("strict", "s"), entry("alwaysStrict", "r")},
	} {
		r, err := p.Build(wire.BuildRequest{ToolVersion: "6.0.3", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: entries}}, Own: []wire.File{},
			LeftOut: []wire.RuleLeftOut{{Rule: "r", Folders: []string{}}}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}})
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(r.Files, func(f wire.BuiltFile) bool { return strings.Contains(f.Text, `"alwaysStrict": false`) }) ||
			len(r.NotDone) != 1 || !strings.Contains(r.NotDone[0].Why, "no value that turns it off") {
			t.Errorf("%s: files %+v, not done %+v", name, r.Files, r.NotDone)
		}
	}
}
