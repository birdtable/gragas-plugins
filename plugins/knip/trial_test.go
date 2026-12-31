package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsWrittenAtWarn: knip has a warning level, so a rule on trial is written at it, and compare does
// not hold a config that warns the type to be weaker.
func TestARuleOnTrialIsWrittenAtWarn(t *testing.T) {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "files", Target: "source", Severity: wire.SeverityError, Trial: true, Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	pkgs := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}}
	out, err := Knip{}.Build(wire.BuildRequest{ToolVersion: "6.56.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: pkgs,
		Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/knip"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Files) == 0 || !strings.Contains(out.Files[0].Text, `"files": "warn"`) && !strings.Contains(out.Files[0].Text, `"files":"warn"`) {
		t.Fatalf("files: %+v", out.Files)
	}
	got, err := Knip{}.Compare(wire.CompareRequest{ToolVersion: "6.56.0", Packages: pkgs, Built: []wire.File{{Path: ".gragas/presets/knip/knip.json", Data: wire.Bytes{Data: []byte(out.Files[0].Text)}}},
		Own: []wire.File{{Path: "knip.json", Data: wire.Bytes{Data: []byte(`{"rules":{"files":"warn"}}`)}}}, Results: []wire.Result{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range got.Lines {
		if l.Verdict == wire.VerdictWeaker {
			t.Errorf("weaker: %+v", l)
		}
	}
}

// TestAPackagesTrialBesideAnEnforcedRootIsNamed: knip runs one rule set, so the type stays an error and the build
// says that the package's rule fails too.
func TestAPackagesTrialBesideAnEnforcedRootIsNamed(t *testing.T) {
	on := func(rule string, trial bool) []wire.BuildEntry {
		return []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "files", Target: "source", Severity: wire.SeverityError, Trial: trial, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}}
	}
	out, err := Knip{}.Build(wire.BuildRequest{ToolVersion: "6.56.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: on("r", false)}, {Folder: "web", Tags: []string{}, Entries: on("t", true)}},
		Own:      []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/knip"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool {
		return n.Rule == "t" && n.What == "level-warn" && slices.Equal(n.Folders, []string{"web"})
	}) {
		t.Errorf("not done: %+v", out.NotDone)
	}
}
