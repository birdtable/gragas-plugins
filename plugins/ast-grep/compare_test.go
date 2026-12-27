package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOnTrialIsLookedForAsItIsWritten: the built file writes a rule on trial as a warning, so that is what compare
// looks for in it and in a project's own copy.
func TestARuleOnTrialIsLookedForAsItIsWritten(t *testing.T) {
	doc := func(severity string) string {
		return "id: a-rule\nlanguage: TypeScript\nseverity: " + severity + "\nrule:\n  pattern: eval($A)\n"
	}
	file := func(name, text string) wire.File {
		return wire.File{Path: name, Data: wire.Bytes{Data: []byte(text)}}
	}
	for name, row := range map[string]struct {
		trial        bool
		built, own   string
		missing      int
		verdict      wire.Verdict
		ours, theirs string
	}{
		"on trial, as built":             {trial: true, built: "warning"},
		"on trial, not in the built":     {trial: true, missing: 1},
		"on trial, built as an error":    {trial: true, built: "error", missing: 1},
		"on trial, own at warning":       {trial: true, built: "warning", own: "warning", verdict: wire.VerdictCovered, ours: `"warning"`, theirs: `"warning"`},
		"on trial, own at error":         {trial: true, built: "warning", own: "error", verdict: wire.VerdictStricter, ours: `"warning"`, theirs: `"error"`},
		"on trial, own at hint":          {trial: true, built: "warning", own: "hint", verdict: wire.VerdictWeaker, ours: `"warning"`, theirs: `"hint"`},
		"on trial, own off":              {trial: true, built: "warning", own: "off", verdict: wire.VerdictWeaker, ours: `"warning"`, theirs: `"off"`},
		"not on trial, own at a warning": {built: "error", own: "warning", verdict: wire.VerdictWeaker, ours: `"error"`, theirs: `"warning"`},
	} {
		entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{
			Key: "a-rule", Target: "source", Severity: wire.SeverityError, Trial: row.trial, Rules: []string{"a"},
			Value: wire.Value(`{"pattern":"eval($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`),
		}}
		ask := wire.CompareRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}}}
		if row.built != "" {
			ask.Built = []wire.File{file("rules.yml", doc(row.built))}
		}
		if row.own != "" {
			ask.Own = []wire.File{file("sgconfig.yml", "ruleDirs: [rules]\n"), file("rules/own.yml", doc(row.own))}
		}
		got := compare(ask)
		if len(got.Missing) != row.missing {
			t.Errorf("%s: missing = %+v, want %d", name, got.Missing, row.missing)
		}
		if row.own == "" {
			if len(got.Lines) != 0 {
				t.Errorf("%s: lines = %+v, want none", name, got.Lines)
			}
			continue
		}
		if len(got.Lines) != 1 {
			t.Errorf("%s: lines = %+v, want one", name, got.Lines)
			continue
		}
		l := got.Lines[0]
		if l.Verdict != row.verdict || string(l.Ours) != row.ours || string(l.Theirs) != row.theirs {
			t.Errorf("%s: %s, ours %s, theirs %s", name, l.Verdict, l.Ours, l.Theirs)
		}
	}
}
