package main

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangeNoEntryHoldsIsNamed: a changed value for a rule that no entry of its key holds is not dropped in silence.
func TestAChangeNoEntryHoldsIsNamed(t *testing.T) {
	t.Parallel()
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD013", Target: "markdown", Severity: wire.SeverityError, Rules: []string{"x"}}}
	for name, c := range map[string]wire.RuleChange{
		"another key":  {Rule: "z", Key: "MD001", Target: "markdown", Value: json.RawMessage(`1`)},
		"another rule": {Rule: "z", Key: "MD013", Target: "markdown", Value: json.RawMessage(`1`)},
	} {
		got, err := Markdownlint{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}}, Changed: []wire.RuleChange{c}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		n := 0
		for _, d := range got.NotDone {
			if d.Rule == "z" && d.What == whatChange && d.Why == "no entry of "+c.Key+" holds the rule" {
				n++
			} else if d.Rule == "z" {
				n += 100
			}
		}
		if n != 1 {
			t.Errorf("%s: not done = %+v, want the change once", name, got.NotDone)
		}
	}
}
