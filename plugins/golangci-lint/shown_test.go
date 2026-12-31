package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueAndAShownRule: a changed value stands in the built file, and a rule at report stands in the second
// file and not in the one the run loads.
func TestAChangedValueAndAShownRule(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("errcheck", "checked"), entry("misspell", "spelled")}}},
		Changed:     []wire.RuleChange{{Rule: "checked", Key: "errcheck", Target: "source", Value: json.RawMessage(`{"check-blank":true}`)}},
		Level:       []wire.RuleLevel{{Rule: "spelled", Level: wire.SetReport}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var loaded, shown string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown += f.Text
		} else {
			loaded += f.Text
		}
	}
	if !strings.Contains(loaded, `"check-blank": true`) && !strings.Contains(loaded, `"check-blank":true`) {
		t.Errorf("the changed value is not in the built file:\n%s", loaded)
	}
	if !strings.Contains(shown, `"spelled"`) || strings.Contains(loaded, "misspell") {
		t.Errorf("the rule at report: shown %q, loaded\n%s", shown, loaded)
	}
}
