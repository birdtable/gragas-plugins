package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsWrittenAtWarn: spectral has a warning level, so a rule on trial is written at it, and compare
// does not hold a ruleset that warns it to be weaker.
func TestARuleOnTrialIsWrittenAtWarn(t *testing.T) {
	req := buildOf(wire.PresetEntry{Key: "info-contact", Target: "source", Severity: wire.SeverityError, Trial: true, Rules: []string{"r"}})
	out, err := Spectral{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Files) == 0 || !strings.Contains(out.Files[0].Text, `"info-contact": "warn"`) {
		t.Fatalf("files: %+v", out.Files)
	}
	file := func(name, text string) []wire.File {
		return []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(text)}}}
	}
	got, err := Spectral{}.Compare(wire.CompareRequest{Packages: req.Packages, Built: file(".gragas/presets/spectral/spectral.yaml", out.Files[0].Text), Own: file(".spectral.yaml", "rules:\n  info-contact: warn\n")})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range got.Lines {
		if l.Verdict == wire.VerdictWeaker {
			t.Errorf("weaker: %+v", l)
		}
	}
}

// TestAPackagesTrialBesideAnEnforcedRootIsNamed: a run names one ruleset, so the build says that the package's
// rule on trial is not written as one.
func TestAPackagesTrialBesideAnEnforcedRootIsNamed(t *testing.T) {
	entry := func(rule string, trial bool) []wire.BuildEntry {
		return []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "info-contact", Target: "source", Severity: wire.SeverityError, Trial: trial, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}}
	}
	req := buildOf()
	req.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: entry("r", false)}, {Folder: "web", Tags: []string{}, Entries: entry("t", true)}}
	out, err := Spectral{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "t" && slices.Equal(n.Folders, []string{"web"}) }) {
		t.Errorf("not done: %+v", out.NotDone)
	}
}
