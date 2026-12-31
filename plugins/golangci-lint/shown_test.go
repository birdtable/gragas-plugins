package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// TestAChangedValueAndAShownRule: a changed value stands in the built file. The second file is a config golangci-lint
// runs, which holds the rules at report and the values that wait, and turns on no other linter.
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
		Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("errcheck", "checked"), entry("misspell", "spelled"), entry("unused", "used")}}},
		Changed:     []wire.RuleChange{{Rule: "checked", Key: "errcheck", Target: "source", Value: json.RawMessage(`{"check-blank":true}`)}},
		Shown:       []wire.RuleChange{{Rule: "checked", Key: "errcheck", Target: "source", Value: json.RawMessage(`{"check-type-assertions":true}`)}},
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
	if strings.Contains(loaded, "misspell") || strings.Contains(loaded, "check-type-assertions") {
		t.Errorf("the built file holds a rule at report or a value that waits:\n%s", loaded)
	}
	var config struct {
		Version string
		Linters struct {
			Default  string
			Enable   []string
			Settings map[string]map[string]any
		}
	}
	if err := yaml.Unmarshal([]byte(shown), &config); err != nil {
		t.Fatalf("the second file is no config: %v\n%s", err, shown)
	}
	on := slices.Sorted(slices.Values(config.Linters.Enable))
	if config.Version != "2" || config.Linters.Default != "none" || !slices.Equal(on, []string{"errcheck", "misspell"}) {
		t.Errorf("the second file turns on %q with default %q, want errcheck and misspell alone:\n%s", on, config.Linters.Default, shown)
	}
	if v := config.Linters.Settings["errcheck"]["check-type-assertions"]; v != true {
		t.Errorf("the value that waits is not in the second file:\n%s", shown)
	}
}

// TestNothingWaitingIsNoSecondFile: with no rule at report and no value that waits, there is nothing to run.
func TestNothingWaitingIsNoSecondFile(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"checked"}}}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			t.Errorf("a second file with nothing in it:\n%s", f.Text)
		}
	}
}

// TestAWaitingValueTheSecondFileCannotHoldIsSaid: golangci-lint holds one value of a linter for every file, so a value
// that waits for one folder of two is in neither file, and that is said of the second file alone.
func TestAWaitingValueTheSecondFileCannotHoldIsSaid(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entries := []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"checked"}}}}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Folder: "a", Entries: entries}, {Folder: "b", Entries: entries}},
		Level:       []wire.RuleLevel{{Rule: "checked", Level: wire.SetReport}},
		Shown:       []wire.RuleChange{{Rule: "checked", Key: "errcheck", Target: "source", Value: json.RawMessage(`{"check-blank":true}`), Folders: []string{"a"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) == 0 || slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.Rule != "checked" || n.What != "level-report" }) {
		t.Errorf("not_done = %+v", got.NotDone)
	}
}
