package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestAnEntryOfAnotherTargetIsRefused(t *testing.T) {
	entry := built("some-rule", false, "r")
	entry.Target = "elsewhere"
	_, err := Squawk{}.Build(buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{entry}}))
	if err == nil || !strings.Contains(err.Error(), "some-rule") {
		t.Errorf("an entry of another target answers %v, want a refusal naming it", err)
	}
}
