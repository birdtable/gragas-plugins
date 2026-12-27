package main

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestRefusalPointsAtItsPackage: an entry that does not read is refused at its own place in the request, also when it
// is in no built file: its id is another package's already, or its rule is left out or at report.
func TestRefusalPointsAtItsPackage(t *testing.T) {
	entry := func(key, rule, value string) wire.BuildEntry {
		e := wire.BuildEntry{Rules: []string{rule}}
		e.Key, e.Target, e.Value, e.Severity = key, "source", json.RawMessage(value), wire.SeverityError
		e.Options = json.RawMessage(`{"language":"ts","rule":{"pattern":"a()"}}`)
		return e
	}
	bad := func(key, rule string) wire.BuildEntry {
		e := entry(key, rule, `true`)
		e.Options = json.RawMessage(`[1]`)
		return e
	}
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		second wire.BuildEntry
		left   []wire.RuleLeftOut
		level  []wire.RuleLevel
	}{
		"an id of its own":         {second: bad("b", "r/b")},
		"an id the root has":       {second: bad("a", "r/a")},
		"a rule that is left out":  {second: bad("b", "r/b"), left: []wire.RuleLeftOut{{Rule: "r/b"}}},
		"a rule that is at report": {second: bad("b", "r/b"), level: []wire.RuleLevel{{Rule: "r/b", Level: wire.SetReport}}},
		"a shared id that is left": {second: bad("a", "r/c"), left: []wire.RuleLeftOut{{Rule: "r/c"}}},
	}
	for name, c := range cases {
		_, err := p.Build(wire.BuildRequest{
			Mark: "gragas:preset", ToolVersion: "0.51.0", LeftOut: c.left, Level: c.level,
			Packages: []wire.BuildPackage{
				{Entries: []wire.BuildEntry{entry("a", "r/a", `true`)}},
				{Folder: "web", Entries: []wire.BuildEntry{entry("d", "r/d", `true`), c.second}},
			},
		})
		var refused *wire.Error
		if !errors.As(err, &refused) || refused.Path != "/packages/1/entries/1/options" {
			t.Errorf("%s: %v (%#v)", name, err, refused)
		}
	}
}
