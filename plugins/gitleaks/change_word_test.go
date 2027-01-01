package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueSaysTheWordGragasKnows: the built file holds the rulebook's value, so a project's changed one is
// answered as "change". Risk: in any other word, check says nothing of the rule.
func TestAChangedValueSaysTheWordGragasKnows(t *testing.T) {
	t.Parallel()
	got, err := Gitleaks{}.Build(wire.BuildRequest{Changed: []wire.RuleChange{{Rule: "r", Key: "k", Target: "source"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].Rule != "r" || got.NotDone[0].What != "change" {
		t.Errorf("not done %+v", got.NotDone)
	}
}
