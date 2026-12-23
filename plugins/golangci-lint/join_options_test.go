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
		`{"rules":{"one":{"deny":[{"pkg":"y"}]}}}`: "linters.settings.depguard.rules.one.deny",
		`{"Rules":{"two":{}}}`:                     "one key to the tool",
		`[1]`:                                      "",
	} {
		_, err := preset(t, bound("a.b.1", `{"rules":{"one":{"deny":[{"pkg":"x"}]}}}`), bound("c.d.1", second))
		var we *wire.Error
		if !errors.As(err, &we) || we.Code != wire.CodeRefused || !strings.Contains(we.Message, want) {
			t.Errorf("%s: %v, want a refusal that says %q", second, err, want)
		}
	}
}
