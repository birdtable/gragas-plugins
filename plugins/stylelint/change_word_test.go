package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueSaysTheWordGragasKnows: a change Stylelint's config cannot take is answered as "change-folder".
// Risk: in any other word, check says nothing of the rule.
func TestAChangedValueSaysTheWordGragasKnows(t *testing.T) {
	t.Parallel()
	got, err := Stylelint{}.Build(wire.BuildRequest{Changed: []wire.RuleChange{{Rule: "r", Key: "k", Target: "source"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].Rule != "r" || got.NotDone[0].What != "change-folder" {
		t.Errorf("not done %+v", got.NotDone)
	}
}

// changedIn is the rows of a package whose two entries, of rules q and r, hold in the same files.
func changedIn(t *testing.T, q, r wire.PresetEntry, decided wire.BuildRequest) []wire.NotDone {
	t.Helper()
	pkg := wire.BuildPackage{}
	for _, e := range []wire.PresetEntry{q, r} {
		e.Target, e.Severity = "source", wire.SeverityError
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: e, Files: []string{"a/**/*.css"}, Exempt: []string{}})
	}
	decided.Packages = []wire.BuildPackage{pkg}
	got, err := Stylelint{}.Build(decided)
	if err != nil {
		t.Fatal(err)
	}
	return got.NotDone
}

// TestAChangeIsRefusedOnlyWhereItIsNotMade: "change-folder" is said of a change a folder cannot be given, and of none the
// file holds. Risk: gragas refuses an init over a value the project has.
func TestAChangeIsRefusedOnlyWhereItIsNotMade(t *testing.T) {
	t.Parallel()
	own := func(rule, key, value string) wire.PresetEntry {
		return wire.PresetEntry{Key: key, Value: wire.Value(value), Rules: []string{rule}}
	}
	one := [2]wire.PresetEntry{own("q", "selector-max-id", "0"), own("r", "max-nesting-depth", "3")}
	parts := [2]wire.PresetEntry{own("q", disallowed+":a", `{"margin":["x"]}`), own("r", disallowed+":b", `{"color":["red"]}`)}
	change := func(e wire.PresetEntry, value string, folders ...string) []wire.RuleChange {
		return []wire.RuleChange{{Rule: "q", Key: e.Key, Target: "source", Value: wire.Value(value), Folders: folders}}
	}
	for name, c := range map[string]struct {
		entries [2]wire.PresetEntry
		decided wire.BuildRequest
		want    []string
	}{
		"changed everywhere, another rule at warn in a folder": {one, wire.BuildRequest{
			Changed: change(one[0], "2"),
			Level:   []wire.RuleLevel{{Rule: "r", Level: wire.SetWarn, Folders: []string{"svc"}}},
		}, []string{"r " + whatWarn + " [svc]"}},
		"changed in a folder": {one, wire.BuildRequest{Changed: change(one[0], "2", "svc")}, []string{"q change-folder [svc]"}},
		"a part changed everywhere, another left out in a folder": {parts, wire.BuildRequest{
			Changed: change(parts[0], `{"margin":["y"]}`),
			LeftOut: []wire.RuleLeftOut{{Rule: "r", Folders: []string{"svc"}}},
		}, []string{"r " + whatLeft + " [svc]"}},
		"the directives' setting left out in a folder": {[2]wire.PresetEntry{own("d", directives, ""), own("r", "max-nesting-depth", "3")}, wire.BuildRequest{
			LeftOut: []wire.RuleLeftOut{{Rule: "d", Folders: []string{"svc"}}},
		}, []string{"d " + whatLeft + " [svc]"}},
		"a part changed in a folder": {parts, wire.BuildRequest{Changed: change(parts[0], `{"margin":["y"]}`, "svc")}, []string{"q change-folder [svc]"}},
	} {
		var got []string
		for _, d := range changedIn(t, c.entries[0], c.entries[1], c.decided) {
			got = append(got, fmt.Sprintf("%s %s %v", d.Rule, d.What, d.Folders))
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
