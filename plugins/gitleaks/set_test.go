package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestDefaultSet: the entry for the whole default set is on for a config that takes the set and switches nothing out;
// a config that leaves the set out, or writes a default rule anew, is not read at all.
func TestDefaultSet(t *testing.T) {
	whole := "[extend]\nuseDefault = true\n"
	own := "\n[[rules]]\nid = \"planted\"\nregex = '''PLANTED_[0-9]{6}'''\n"
	for _, row := range []struct {
		name, text, refused string
		on                  bool
	}{
		{name: "clean, with a rule of its own", text: whole + own, on: true},
		{name: "a rule disabled", text: whole + "disabledRules = [\"generic-api-key\"]\n"},
		{name: "useDefault missing", text: own, refused: "useDefault = true"},
		{name: "a default id written anew", text: whole + strings.Replace(own, "planted", "generic-api-key", 1), refused: "the id of a default rule"},
		{name: "a rule named as the set", text: whole + strings.Replace(own, "planted", defaultSetKey, 1), refused: "the name of the entry"},
	} {
		t.Run(row.name, func(t *testing.T) {
			cfg := []wire.Config{conf(".gitleaks.toml", row.text)}
			resp, err := Gitleaks{}.Entries(wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Target: "source"})
			if row.refused != "" {
				if err == nil || !strings.Contains(err.Error(), row.refused) {
					t.Fatalf("want a refusal naming %q, got %v", row.refused, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range resp.Entries {
				if e.Key == defaultSetKey {
					if e.On != row.on || e.On != (e.Severity == wire.SeverityError) {
						t.Errorf("on %v with severity %q, want on %v", e.On, e.Severity, row.on)
					}
					return
				}
			}
			t.Error("no entry for the default set")
		})
	}
}

// TestPresetOfTheDefaultSet: on, it adds nothing to the placed file; off, it is refused.
func TestPresetOfTheDefaultSet(t *testing.T) {
	preset := func(off bool) (wire.PresetResponse, error) {
		e := wire.PresetEntry{Key: defaultSetKey, Target: "source", Off: off}
		return Gitleaks{}.Preset(wire.PresetRequest{ToolVersion: "8.30.1", Mark: "mine", Inputs: []wire.File{}, Entries: []wire.PresetEntry{e}})
	}
	if resp, err := preset(false); err != nil || len(resp.Files) != 1 || resp.Files[0].Text != "# mine\n[extend]\nuseDefault = true\n" {
		t.Errorf("on: %+v, %v", resp.Files, err)
	}
	if _, err := preset(true); err == nil {
		t.Error("off was not refused")
	}
}
