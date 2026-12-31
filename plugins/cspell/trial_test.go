package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsNamed: cspell has no warning level, so a rule on trial is written as any other and named.
func TestARuleOnTrialIsNamed(t *testing.T) {
	e := spelling("en-GB", "", "r")
	e.Trial = true
	out := built(t, wire.BuildRequest{Packages: rootOf(e)})
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == whatWarn }) {
		t.Errorf("not done %+v", out.NotDone)
	}
}
