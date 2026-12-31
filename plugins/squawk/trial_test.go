package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsNamed: squawk has no warning level, so a rule on trial fails a run, and the build says so.
func TestARuleOnTrialIsNamed(t *testing.T) {
	e := built("ban-drop-column", false, "r")
	e.Trial = true
	out, err := Squawk{}.Build(buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{e}}))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == "level-warn" }) {
		t.Errorf("not done: %+v", out.NotDone)
	}
}
