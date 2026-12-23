package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func presetOf(t *testing.T, entries ...wire.PresetEntry) (wire.PresetResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Preset(wire.PresetRequest{ToolVersion: "18.9.0", Mark: "m", Inputs: []wire.File{}, Entries: entries})
}

func entry(key, rule, value, options string) wire.PresetEntry {
	return wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(value), Options: json.RawMessage(options), Rules: []string{rule}}
}

// TestTwoBindingsOfOneRule: of two bindings of one key that state it otherwise, the one of the least rule is
// written whole and the other is named in a note, as the declarative writer ships them.
func TestTwoBindingsOfOneRule(t *testing.T) {
	resp, err := presetOf(t,
		entry("no-circular", "r.2", `{"circular":true}`, `{"path":"^lib"}`),
		entry("no-circular", "r.1", `{"circular":true}`, `{"path":"^src"}`))
	if err != nil {
		t.Fatal(err)
	}
	text := resp.Files[0].Text
	if !strings.Contains(text, `"^src"`) || strings.Contains(text, `"^lib"`) || strings.Count(text, `"name"`) != 1 {
		t.Errorf("preset\n%s\nwant the rule of r.1 alone", text)
	}
	if len(resp.Notes) != 1 || !strings.Contains(resp.Notes[0], "r.2") {
		t.Errorf("notes %q, want one naming r.2", resp.Notes)
	}
}

// TestARuleWithNoToIsRefused: dependency-cruiser refuses a forbidden rule with no to, so an entry with no value is
// refused at it.
func TestARuleWithNoToIsRefused(t *testing.T) {
	_, err := presetOf(t, entry("no-circular", "r.1", ``, `{"path":"."}`))
	var refused *wire.Error
	if !errors.As(err, &refused) || refused.Path != "/entries/0/value" {
		t.Fatalf("%v, want a refusal at /entries/0/value", err)
	}
}

// TestOptionsReadFromAConfigAreRefused: an entry read from a config carries the config's options beside the rule's from,
// which are no attribute of a from, so a preset of that entry is refused at it.
func TestOptionsReadFromAConfigAreRefused(t *testing.T) {
	_, err := presetOf(t, entry("no-circular", "r.1", `{"circular":true}`, `{"config.options":{"moduleSystems":["amd"]},"path":"."}`))
	var refused *wire.Error
	if !errors.As(err, &refused) || refused.Path != "/entries/0/options" || !strings.Contains(refused.Message, "config.options") {
		t.Fatalf("%v, want a refusal at /entries/0/options naming config.options", err)
	}
}
