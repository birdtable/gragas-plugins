package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestOneRuleOfAnIDOverPackagesLosesNothingUnsaid: one rules.yml holds one rule of an id, so where it cannot carry a
// package's own entry, the rule runs wider there and not_done names the rule and the folder; it is never lost, and
// the build is never refused.
func TestOneRuleOfAnIDOverPackagesLosesNothingUnsaid(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(severity wire.Severity, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "k", Target: "source", Severity: severity, Rules: rules,
			Value: wire.Value(`{"pattern":"eval($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`)}}
	}
	plainEntry := entry(wire.SeverityError, "r")
	narrow, exempt := plainEntry, plainEntry
	narrow.Files = []string{"**/*.tsx"}
	exempt.Exempt = []string{"**/*.test.ts"}
	pkg := func(folder string, entries ...wire.BuildEntry) wire.BuildPackage {
		return wire.BuildPackage{Folder: folder, Entries: entries}
	}
	for name, c := range map[string]struct {
		packages  []wire.BuildPackage
		level     []wire.RuleLevel
		notDone   []string
		has, lack string
	}{
		"a package lacks it between two that have it": {
			packages: []wire.BuildPackage{pkg("", plainEntry), pkg("apps"), pkg("apps/web", plainEntry)},
			notDone:  []string{"r left-out apps"}, lack: `"ignores"`},
		"a package lacks it and none below has it": {
			packages: []wire.BuildPackage{pkg("", plainEntry), pkg("apps")}, has: `"ignores":["apps/**"]`},
		"an exemption of the package above": {
			packages: []wire.BuildPackage{pkg("", exempt), pkg("apps/web", plainEntry)},
			notDone:  []string{"r exempt "}, lack: `"ignores"`},
		"the same exemption in both": {
			packages: []wire.BuildPackage{pkg("", exempt), pkg("apps/web", exempt)}, has: `"**/*.test.ts"`},
		"narrower files below": {
			packages: []wire.BuildPackage{pkg("", plainEntry), pkg("apps/web", narrow)},
			notDone:  []string{"r files apps/web"}, lack: `"files"`},
		"another level below": {
			packages: []wire.BuildPackage{pkg("", plainEntry), pkg("apps/web", entry(wire.SeverityWarning, "r"))},
			notDone:  []string{"r entry apps/web"}, has: `"severity":"error"`},
		"two rules of one id that differ only in the rules": {
			packages: []wire.BuildPackage{pkg("", plainEntry, entry(wire.SeverityError, "s"))}, has: `"id":"k"`},
		"one rule of two set to warn": {
			packages: []wire.BuildPackage{pkg("", entry(wire.SeverityError, "r", "s"))},
			level:    []wire.RuleLevel{{Rule: "r", Level: wire.SetWarn}},
			notDone:  []string{"r level-warn "}, has: `"severity":"error"`},
	} {
		got, err := m.Build(wire.BuildRequest{ToolVersion: "0.51.0", Mark: "m", Packages: c.packages, Level: c.level})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var said []string
		for _, n := range got.NotDone {
			said = append(said, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
		}
		text := strings.ReplaceAll(strings.ReplaceAll(got.Files[0].Text, ": ", ":"), ", ", ",")
		if !slices.Equal(said, c.notDone) || !strings.Contains(text, c.has) || c.lack != "" && strings.Contains(text, c.lack) {
			t.Errorf("%s: not done %q, want %q; the file, with %q and without %q:\n%s", name, said, c.notDone, c.has, c.lack, text)
		}
	}
}
