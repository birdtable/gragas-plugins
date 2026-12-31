package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleAtReportStandsInTheSecondFileAlone: a changed value stands in the built file, and a rule at report stands in
// the second file and in no file a run loads.
func TestARuleAtReportStandsInTheSecondFileAlone(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule, value, options string) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{rule}}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	got, err := Tsc{p}.Build(wire.BuildRequest{
		ToolVersion: "6.0.3", Mark: "m",
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("noImplicitReturns", "returns", "true", ""), entry("noUnusedLocals", "unused", "true", "")}}},
		Changed:  []wire.RuleChange{{Rule: "returns", Key: "noImplicitReturns", Target: "source", Value: wire.Value(`false`)}},
		Level:    []wire.RuleLevel{{Rule: "unused", Level: wire.SetReport}},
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
	if !strings.Contains(loaded, `"noImplicitReturns": false`) {
		t.Errorf("the changed value is not in a built file:\n%s", loaded)
	}
	if !strings.Contains(shown, `"unused"`) || strings.Contains(loaded, `"noUnusedLocals": true`) {
		t.Errorf("the rule at report: shown %q, loaded\n%s", shown, loaded)
	}
}
