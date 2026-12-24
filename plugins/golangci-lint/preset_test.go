package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func preset(t *testing.T, entries ...wire.PresetEntry) (wire.PresetResponse, error) {
	t.Helper()
	return newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: noSettings(), Entries: entries})
}

// parsed is the preset's one file as strict JSON: it fails where the file holds anything the merge would refuse.
func parsed(t *testing.T, r wire.PresetResponse) map[string]any {
	t.Helper()
	if len(r.Files) != 1 || r.Files[0].Path != ".golangci.yml" {
		t.Fatalf("files %v, want .golangci.yml alone", r.Files)
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(r.Files[0].Text), &doc); err != nil {
		t.Fatalf("the preset is not strict JSON: %v\n%s", err, r.Files[0].Text)
	}
	return doc
}

// listOf is the linters of the preset's linters.enable, in order.
func listOf(t *testing.T, r wire.PresetResponse) []string {
	t.Helper()
	enable := parsed(t, r)["linters"].(map[string]any)["enable"].([]any)
	var out []string
	for _, e := range enable {
		out = append(out, e.(string))
	}
	return out
}

// A linter bound by several rules is listed once, in the SDK's order, whether its rules come in one entry or in two.
// The six are depguard's in gragas's committed .golangci.yml. Risk: depguard listed once for each rule, or the
// file carrying a comment the merge refuses.
func TestALinterIsListedOnceWhateverBindsIt(t *testing.T) {
	r, err := preset(t,
		wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"tests.doubles.2", "arch.shared.7", "go.style.5", "arch.ports.11"},
			Options: []byte(`{"rules": {"main": {"deny": [{"pkg": "os/exec", "desc": "no"}]}}}`)},
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
		wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"cli.look.1", "arch.ports.24"}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(listOf(t, r), ","), "depguard,errcheck"; got != want {
		t.Errorf("list %s, want %s", got, want)
	}
}

// An entry of a target the tool does not cover is refused by name, never left out with a note.
func TestAnEntryOfAnotherTargetIsRefused(t *testing.T) {
	_, err := preset(t,
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
		wire.PresetEntry{Key: "lychee", Target: "docs", Severity: wire.SeverityError, Rules: []string{"docs.links.1"}},
	)
	var we *wire.Error
	if !errors.As(err, &we) || we.Path != "/entries/1/target" || !strings.Contains(we.Message, "docs.links.1") {
		t.Fatalf("want a refusal at /entries/1/target that names the rule, got %v", err)
	}
}

// A refusal points at the entry as the engine sent it, though the SDK was asked with one copy of it for each rule.
// Risk: a refusal at /entries/3 for a request of two entries, which the engine cannot show the person.
func TestARefusalPointsAtTheEnginesEntry(t *testing.T) {
	_, err := preset(t,
		wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"arch.ports.11", "arch.ports.24", "arch.shared.7"}},
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Options: json.RawMessage(`[1]`), Rules: []string{"go.err.1", "go.err.3"}},
	)
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/entries/1/options" {
		t.Fatalf("want a refusal at /entries/1/options, got %v", err)
	}
}

// An entry that names no rule is refused at its rules: no copy of it can be made, and the SDK takes an entry's first.
func TestAnEntryWithNoRuleIsRefused(t *testing.T) {
	_, err := preset(t,
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
		wire.PresetEntry{Key: "govet", Target: "source", Severity: wire.SeverityError},
	)
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/entries/1/rules" {
		t.Fatalf("want a refusal at /entries/1/rules, got %v", err)
	}
}

// A linter's name from golangci-lint 1 is refused and its name now is said, whether the entry is on or off. Risk: a
// preset that golangci-lint refuses whole as an unknown linter.
func TestAnOldLinterNameIsRefused(t *testing.T) {
	for old, now := range map[string]string{
		"gosimple": "staticcheck", "stylecheck": "staticcheck", "Stylecheck": "staticcheck", "megacheck": "staticcheck",
		"gas": "gosec", "goerr113": "err113", "gomnd": "mnd", "logrlint": "loggercheck", "vet": "govet", "vetshadow": "govet",
	} {
		for _, off := range []bool{false, true} {
			entry := wire.PresetEntry{Key: old, Target: "source", Off: off, Rules: []string{"go.style.1"}}
			if !off {
				entry.Severity = wire.SeverityError
			}
			_, err := preset(t,
				wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1", "go.err.3"}},
				entry,
			)
			var we *wire.Error
			if !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/entries/1/key" || !strings.Contains(err.Error(), "name "+now) {
				t.Errorf("%s (off %v): want a refusal at /entries/1/key that names %s, got %v", old, off, now, err)
			}
		}
	}
}

func TestEntryOfTurnsACopysPointerBack(t *testing.T) {
	from := []int{0, 0, 0, 1, 1}
	for at, want := range map[string]string{
		"/entries/0":          "/entries/0",
		"/entries/2/options":  "/entries/0/options",
		"/entries/3":          "/entries/1",
		"/entries/4/value/a":  "/entries/1/value/a",
		"/entries/4/":         "/entries/1/",
		"/entries/5/options":  "/entries/5/options",
		"/entries/04/options": "/entries/04/options",
		"/entries/x":          "/entries/x",
		"/inputs/0":           "/inputs/0",
		"/mark":               "/mark",
		"":                    "",
	} {
		if got := entryOf(at, from); got != want {
			t.Errorf("entryOf(%q) = %q, want %q", at, got, want)
		}
	}
}

// noSettings is the input of a rulebook that sets nothing by hand.
func noSettings() []wire.File { return settingsOfText("{}\n") }

// settingsOfText is the input of a rulebook whose settings.yml holds text.
func settingsOfText(text string) []wire.File {
	return []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: []byte(text)}}}
}

// A settings.yml that no run would be given, or that writes a key as one dotted name, is refused when the preset is
// written.
func TestSettingsRefusedAtThePreset(t *testing.T) {
	for _, k := range []struct{ name, text, said string }{
		{"a dotted severity", `{"severity.default":"info"}`, "severity.default"},
		{"a dotted block", `{"linters.settings.errcheck":{"check-blank":true}}`, "linters.settings.errcheck"},
		{"ruleguard rules", `{"linters":{"settings":{"gocritic":{"settings":{"ruleguard":{"rules":"rules.go"}}}}}}`, "ruleguard"},
		{"a format's path", `{"output":{"formats":{"json":{"path":"out.json"}}}}`, "output.formats.json.path"},
		{"fixes applied", `{"issues":{"fix":true}}`, "issues.fix"},
		{"fixes applied, another case", `{"issues":{"Fix":true}}`, "issues.fix"},
		{"go.mod written", `{"run":{"modules-download-mode":"mod"}}`, "run.modules-download-mode"},
	} {
		_, err := newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Inputs: settingsOfText(k.text), Entries: []wire.PresetEntry{
			{Key: "gocritic", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.2"}}}})
		if err == nil || !strings.Contains(err.Error(), k.said) {
			t.Errorf("%s: %v, want a refusal that names %s", k.name, err, k.said)
		}
	}
}
