package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func bound(rule, opts string) wire.PresetEntry {
	return wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(`true`), Options: json.RawMessage(opts), Rules: []string{rule}}
}

// Each entry's options are written under linters.settings, the blocks of two entries side by side. Risk: a rule's
// setting left out of the file without a word, so the tool holds nothing for it.
func TestAnEntrysOptionsAreWritten(t *testing.T) {
	r, err := preset(t,
		bound("a.b.1", `{"rules":{"one":{"deny":[{"pkg":"x"}]}}}`),
		bound("c.d.1", `{"rules":{"two":{"deny":[{"pkg":"y"}]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	rules := parsed(t, r)["linters"].(map[string]any)["settings"].(map[string]any)["depguard"].(map[string]any)["rules"]
	got, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"one":{"deny":[{"pkg":"x"}]},"two":{"deny":[{"pkg":"y"}]}}`; string(got) != want {
		t.Errorf("rules %s, want %s", got, want)
	}
}

// One key with two values is refused by name, and so is one key in two spellings. Risk: one rule's list written over
// another's.
func TestAKeyWithTwoValuesIsRefused(t *testing.T) {
	for second, want := range map[string]string{
		`{"rules":{"one":{"deny":[{"pkg":"y"}]}}}`:          "linters.settings.depguard.rules.one ",
		`{"rules":{"one":{"files":["a/**"]}}}`:              "linters.settings.depguard.rules.one ",
		`{"list-mode":"strict"}`:                            "linters.settings.depguard.list-mode ",
		`{"rules":{"one":{"deny":[{"pkg":"x"}]},"One":{}}}`: "one key to the tool",
		`[1]`: "",
	} {
		_, err := preset(t, bound("a.b.1", `{"rules":{"one":{"deny":[{"pkg":"x"}]}}}`), bound("c.d.1", second))
		var we *wire.Error
		if !errors.As(err, &we) || we.Code != wire.CodeRefused || !strings.Contains(we.Message, want) {
			t.Errorf("%s: %v, want a refusal that says %q", second, err, want)
		}
	}
}

// TestBlocksWithTheSameKeysJoin: a member of one name written the same twice is one member, and another name stands
// beside it.
func TestBlocksWithTheSameKeysJoin(t *testing.T) {
	one := `{"rules":{"one":{"deny":[{"pkg":"x"}]}}}`
	both := `{"rules":{"one":{"deny":[{"pkg":"x"}]},"two":{"deny":[{"pkg":"y"}]}}}`
	if _, err := preset(t, bound("a.b.1", one), bound("c.d.1", both)); err != nil {
		t.Error(err)
	}
}

// TestALintersSettingsHaveOneHome: settings.yml's block and an entry's options that hold other keys are refused by
// name, as two entries' are.
func TestALintersSettingsHaveOneHome(t *testing.T) {
	entry := wire.PresetEntry{Key: "sloglint", Target: "source", Severity: wire.SeverityError, Rules: []string{"a.b.1"},
		Options: json.RawMessage(`{"forbidden-keys":["time"]}`)}
	_, err := newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Entries: []wire.PresetEntry{entry},
		Inputs: []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: []byte(`{"linters":{"settings":{"sloglint":{"no-global":"all"}}}}`)}}}})
	if err == nil || !strings.Contains(err.Error(), "linters.settings.sloglint.forbidden-keys") {
		t.Errorf("got %v, want a refusal that names the key", err)
	}
}

// TestAnEmptyBlockIsABlock: settings.yml's empty block holds other keys than an entry's options.
func TestAnEmptyBlockIsABlock(t *testing.T) {
	_, err := newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0",
		Entries: []wire.PresetEntry{bound("a.b.1", `{"rules":{"one":{}}}`)},
		Inputs:  []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: []byte(`{"linters":{"settings":{"depguard":{}}}}`)}}}})
	if err == nil || !strings.Contains(err.Error(), "linters.settings.depguard.rules") {
		t.Errorf("got %v, want a refusal that names the key", err)
	}
}

// TestOnlyAClashIsNoted: two entries of one linter whose options join are written whole and no note says otherwise;
// two that state the severity otherwise are noted.
func TestOnlyAClashIsNoted(t *testing.T) {
	one := bound("a.b.1", `{"rules":{"one":{}}}`)
	two := bound("c.d.1", `{"rules":{"two":{}}}`)
	r, err := preset(t, one, two)
	if err != nil || len(r.Notes) != 0 {
		t.Fatalf("got %v and notes %q, want neither", err, r.Notes)
	}
	two.Severity = wire.SeverityWarning
	r, err = preset(t, one, two)
	if err != nil || !strings.Contains(strings.Join(r.Notes, "\n"), "severity") {
		t.Errorf("got %v and notes %q, want the severity noted", err, r.Notes)
	}
}

// TestABlockThatFallsIsSaid: the only binding of depguard waits for a project's values, so the preset holds no entry
// of it. settings.yml's block is left out, the preset says so, and the filled entry's merge does not bring it back.
func TestABlockThatFallsIsSaid(t *testing.T) {
	built, err := newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Entries: []wire.PresetEntry{},
		Inputs: []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: []byte(`{"linters":{"settings":{"depguard":{"rules":{"book":{}}}}}}`)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(built.Notes, "\n"), "linters.settings.depguard is left out of the file") ||
		!strings.Contains(strings.Join(built.Notes, "\n"), "not this block") {
		t.Errorf("notes %q do not say that the block falls", built.Notes)
	}
	got, err := mergeFilled(t, built.Files[0].Text, filled("depguard", `{"rules":{"own":{}}}`))
	if err != nil || strings.Contains(got, `"book"`) {
		t.Errorf("got %v and %s, want the filled entry alone", err, got)
	}
}
