package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueReachesTheRuleItIsFor: one id is one rule of ast-grep, so a change for a rule it holds changes it
// and each other rule of the id is named; a change for a rule that is left out, or that no entry holds, changes nothing.
func TestAChangedValueReachesTheRuleItIsFor(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "k", Target: "source", Severity: wire.SeverityError, Rules: rules,
			Value: wire.Value(`{"pattern":"eval($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`)}}
	}
	for name, c := range map[string]struct {
		rule    string
		left    []wire.RuleLeftOut
		changed bool
		notDone []string
		// the folder of the package, and a folder for which s asks the same change
		pkg, elsewhere string
	}{
		"the other rule of the id is named":  {rule: "r", changed: true, notDone: []string{"s change "}},
		"the changed rule is left out":       {rule: "r", left: []wire.RuleLeftOut{{Rule: "r"}}},
		"no entry holds the rule":            {rule: "none", notDone: []string{"none change-folder "}},
		"the same change for another folder": {rule: "r", changed: true, pkg: "a", elsewhere: "b", notDone: []string{"s change a"}},
	} {
		changes := []wire.RuleChange{{Rule: c.rule, Key: "k", Target: "source", Value: wire.Value(`{"pattern":"exec($A)"}`)}}
		if c.elsewhere != "" {
			other := changes[0]
			other.Rule, other.Folders = "s", []string{c.elsewhere}
			changes = append(changes, other)
		}
		got, err := m.Build(wire.BuildRequest{
			ToolVersion: "0.51.0", Packages: []wire.BuildPackage{{Folder: c.pkg, Entries: []wire.BuildEntry{entry("r", "s")}}}, LeftOut: c.left,
			Changed: changes,
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, n := range got.NotDone {
			if strings.HasPrefix(n.What, "change") {
				said = append(said, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
			}
		}
		var text string
		for _, f := range got.Files {
			text += f.Text
		}
		if strings.Contains(text, "exec($A)") != c.changed || !slices.Equal(said, c.notDone) {
			t.Errorf("%s: not_done %q, want %q\n%s", name, said, c.notDone, text)
		}
	}
}
