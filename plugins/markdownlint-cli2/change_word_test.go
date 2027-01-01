package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueSaysTheWordGragasKnows: a markdownlint rule has no value to change, which is "change"; where no entry
// holds the rule, it is "change-folder". Risk: in any other word, check says nothing of the rule.
func TestAChangedValueSaysTheWordGragasKnows(t *testing.T) {
	t.Parallel()
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD001", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}}}
	for name, c := range map[string]struct{ rule, word string }{
		"a rule an entry holds": {"r", "change"},
		"a rule no entry holds": {"other", "change-folder"},
	} {
		got, err := Markdownlint{}.Build(wire.BuildRequest{
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Changed:  []wire.RuleChange{{Rule: c.rule, Key: "MD001", Target: "source"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.NotDone) != 1 || got.NotDone[0].Rule != c.rule || got.NotDone[0].What != c.word {
			t.Errorf("%s: not done %+v", name, got.NotDone)
		}
	}
}
