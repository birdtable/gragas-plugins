package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsNamed: jscpd has no warning level, so a rule on trial fails a run, and the build says so.
func TestARuleOnTrialIsNamed(t *testing.T) {
	e := buildEntry(usual, "r")
	e.Trial = true
	out, err := Jscpd{}.Build(wire.BuildRequest{ToolVersion: "5.4.4", Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{e}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == "level-warn" }) {
		t.Errorf("not done: %+v", out.NotDone)
	}
}
