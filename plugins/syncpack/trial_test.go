package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsAWarning: a code on trial is asked at warning. A code syncpack fails a run on is named, a suspect
// code does not set strict, and compare does not hold a config that warns it to be weaker.
func TestARuleOnTrialIsAWarning(t *testing.T) {
	on := func(code, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: code, Target: "source", Severity: wire.SeverityError, Trial: true, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	}
	pkgs := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{on("DiffersToHighestOrLowestSemver", "r"), on("RefuseToPinLocal", "s")}}}
	out, err := Syncpack{}.Build(wire.BuildRequest{ToolVersion: "15.5.0", Packages: pkgs})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == "level-warn" }) {
		t.Errorf("not done: %+v", out.NotDone)
	}
	for _, f := range out.Files {
		if strings.Contains(f.Text, "strict") {
			t.Errorf("a trial rule set strict: %s", f.Text)
		}
	}
	got, err := Syncpack{}.Compare(wire.CompareRequest{ToolVersion: "15.3.3", Packages: pkgs, Built: []wire.File{{Path: ".gragas/presets/syncpack/syncpackrc.json", Data: wire.Bytes{Data: []byte("{}\n")}}},
		Own: []wire.File{{Path: "project.json", Data: wire.Bytes{Data: []byte(`{"versionGroups":[{"severity":{"DiffersToHighestOrLowestSemver":"warn"}}]}`)}}}, Results: []wire.Result{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range got.Lines {
		if l.Verdict == wire.VerdictWeaker {
			t.Errorf("weaker: %+v", l)
		}
	}
}
