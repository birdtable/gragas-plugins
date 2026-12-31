package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsNamed: actionlint has no warning level, so a rule on trial fails a run as any other and is named.
func TestARuleOnTrialIsNamed(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "runner-label", Target: "source", Severity: wire.SeverityError, Trial: true, Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	out, err := p.Build(wire.BuildRequest{ToolVersion: "1.7.12", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}},
		Own:      []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == "level" }) {
		t.Errorf("not done %+v", out.NotDone)
	}
}
