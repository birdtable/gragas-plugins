package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestBuildLeavesOutWhatTheVersionLacks: below 18.0.0 an entry whose rule Stylelint lacks is named as not held and
// not written, that rule alone. From 18.0.0 on it is written.
func TestBuildLeavesOutWhatTheVersionLacks(t *testing.T) {
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}}
	}
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{
		entry("color-no-hex", "r.1"), entry("value-no-invalid", "r.2"), entry("at-charset-rule-no-invalid", "r.3"),
	}}}
	for version, lacks := range map[string][]string{"17.16.0": {"r.2", "r.3"}, "18.2.0": nil} {
		got, err := Stylelint{}.Build(wire.BuildRequest{ToolVersion: version, Packages: packages})
		if err != nil {
			t.Fatal(err)
		}
		var text string
		for _, f := range got.Files {
			text += f.Text
		}
		var said []string
		for _, n := range got.NotDone {
			said = append(said, n.Rule)
			if n.What != whatEntry || !strings.Contains(n.Why, version) {
				t.Errorf("%s: %+v", version, n)
			}
		}
		if !slices.Equal(said, lacks) {
			t.Errorf("%s: not done %q, want %q", version, said, lacks)
		}
		written := strings.Contains(text, "value-no-invalid") || strings.Contains(text, "at-charset-rule-no-invalid")
		if !strings.Contains(text, "color-no-hex") || written != (lacks == nil) {
			t.Errorf("%s: %s", version, text)
		}
	}
}

// TestBuildLeavesOutWhatTheVersionDropped: a rule 18.0.0 no longer has is named as not held from there on, and
// written below it.
func TestBuildLeavesOutWhatTheVersionDropped(t *testing.T) {
	const rule = "declaration-block-single-line-max-declarations"
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{
		{PresetEntry: wire.PresetEntry{Key: rule, Target: "source", Severity: wire.SeverityError, Rules: []string{"r.1"}}},
	}}}
	for version, dropped := range map[string]bool{"17.16.0": false, "18.2.0": true} {
		got, err := Stylelint{}.Build(wire.BuildRequest{ToolVersion: version, Packages: packages})
		if err != nil {
			t.Fatal(err)
		}
		var text string
		for _, f := range got.Files {
			text += f.Text
		}
		named := len(got.NotDone) == 1 && got.NotDone[0].Rule == "r.1" && strings.Contains(got.NotDone[0].Why, version)
		if named != dropped || strings.Contains(text, rule) == dropped {
			t.Errorf("%s: %+v %s", version, got.NotDone, text)
		}
	}
}

// TestCompareSaysWhichWayAnIgnoreListDiffers: by set, never by count.
func TestCompareSaysWhichWayAnIgnoreListDiffers(t *testing.T) {
	const ours = `{"ignoreAtRules":["each","use"]}`
	for theirs, want := range map[string]struct {
		side  int
		known bool
	}{
		`{"ignoreAtRules":["use","each"]}`: {0, true},
		`{"ignoreAtRules":["use"]}`:        {1, true},
		`{}`:                               {1, true},
		`{"ignoreAtRules":["each","use","mixin"]}`: {-1, true},
		`{"ignoreAtRules":["each","mixin"]}`:       {0, false},
		`{"ignoreAtRules":["mixin"]}`:              {0, false},
		`{"ignoreAtRules":["use","/^e/"]}`:         {0, false},
		`{"ignoreAtRules":["each","use","/^m/"]}`:  {0, false},
		`{"ignoreAtRules":"use"}`:                  {0, false},
		`{"ignoreAtRules":["use"],"except":["x"]}`: {0, false},
	} {
		side, known := stands(wire.PresetEntry{Key: "at-rule-no-unknown", Severity: wire.SeverityError, Options: wire.Value(ours)},
			wire.Entry{Key: "at-rule-no-unknown", On: true, Severity: wire.SeverityError, Value: wire.Value("true"), Options: wire.Value(theirs)})
		if side != want.side || known != want.known {
			t.Errorf("%s: %d %v, want %d %v", theirs, side, known, want.side, want.known)
		}
	}
	// our options may be written as null, which is no option of ours
	side, known := stands(wire.PresetEntry{Key: "at-rule-no-unknown", Severity: wire.SeverityError, Options: wire.Value("null")},
		wire.Entry{Key: "at-rule-no-unknown", On: true, Severity: wire.SeverityError, Value: wire.Value("true"), Options: wire.Value(`{"ignoreAtRules":["x"]}`)})
	if side != -1 || !known {
		t.Errorf("null options of ours: %d %v, want -1 true", side, known)
	}
}
