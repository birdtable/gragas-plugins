package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func reportEntry(key string, value bool, rules ...string) wire.BuildEntry {
	v := wire.Value("false")
	if value {
		v = wire.Value("true")
	}
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: v, Rules: rules}}
}

// loadedAt is the built tsconfig.json with the rules of report at report and those of skipped left out, and not_done.
func loadedAt(t *testing.T, report, skipped []string, entries ...wire.BuildEntry) (string, []wire.NotDone) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	req := wire.BuildRequest{ToolVersion: "6.0.3", VersionFrom: wire.VersionManifest, Mark: "m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: entries}}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
	for _, r := range report {
		req.Level = append(req.Level, wire.RuleLevel{Rule: r, Level: wire.SetReport, Folders: []string{}})
	}
	for _, r := range skipped {
		req.LeftOut = append(req.LeftOut, wire.RuleLeftOut{Rule: r, Folders: []string{}})
	}
	got, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		if f.Role == wire.RoleBuilt {
			return f.Text, got.NotDone
		}
	}
	t.Fatalf("no built file: %+v", got.Files)
	return "", nil
}

// TestARuleAtReportSaysNothingOfItsOption: the built file holds the option of a rule at report neither on nor off, so
// the project's own build answers as before.
func TestARuleAtReportSaysNothingOfItsOption(t *testing.T) {
	t.Parallel()
	for key, strict := range stricterWhen {
		loaded, notDone := loadedAt(t, []string{"r"}, nil, reportEntry(key, strict, "r"))
		if strings.Contains(loaded, `"`+key+`"`) || len(notDone) != 0 {
			t.Errorf("%s at report: not done %+v, built\n%s", key, notDone, loaded)
		}
	}
}

// TestARuleLeftOutAndAtReportIsLeftOut: its option is set the other way, as for a rule left out alone.
func TestARuleLeftOutAndAtReportIsLeftOut(t *testing.T) {
	t.Parallel()
	loaded, _ := loadedAt(t, []string{"r"}, []string{"r"}, reportEntry("strict", true, "r"))
	if !strings.Contains(loaded, `"strict": false`) {
		t.Errorf("left out and at report:\n%s", loaded)
	}
	// one rule of the entry left out and the other at report: nothing holds the option, and the one left out turns it off
	loaded, _ = loadedAt(t, []string{"r"}, []string{"s"}, reportEntry("noUnusedLocals", true, "r", "s"))
	if !strings.Contains(loaded, `"noUnusedLocals": false`) {
		t.Errorf("one left out, one at report:\n%s", loaded)
	}
}

// TestAnOptionAnotherRuleHoldsStaysOn: a rule at report beside a rule that holds the option is named, and an option of
// the strict family is written where strict alone is at report.
func TestAnOptionAnotherRuleHoldsStaysOn(t *testing.T) {
	t.Parallel()
	held := func(notDone []wire.NotDone) bool {
		return slices.ContainsFunc(notDone, func(n wire.NotDone) bool { return n.Rule == "r" && strings.Contains(n.Why, "stays on there") })
	}
	loaded, notDone := loadedAt(t, []string{"r"}, nil, reportEntry("noUnusedLocals", true, "r", "s"))
	if !strings.Contains(loaded, `"noUnusedLocals": true`) || !held(notDone) {
		t.Errorf("beside a rule of the entry: not done %+v, built\n%s", notDone, loaded)
	}
	loaded, notDone = loadedAt(t, []string{"r"}, nil, reportEntry("strict", true, "s"), reportEntry("noImplicitAny", true, "r"))
	if !strings.Contains(loaded, `"strict": true`) || strings.Contains(loaded, `"noImplicitAny"`) || !held(notDone) {
		t.Errorf("under strict: not done %+v, built\n%s", notDone, loaded)
	}
	loaded, _ = loadedAt(t, []string{"r"}, nil, reportEntry("strict", true, "r"), reportEntry("noImplicitAny", true, "s"))
	if !strings.Contains(loaded, `"noImplicitAny": true`) || strings.Contains(loaded, `"strict"`) {
		t.Errorf("strict at report over a member that holds:\n%s", loaded)
	}
}

// TestAWaitingValueIsNotInTheBuiltFile: the built file holds the value in force, and the one that waits is not written
// there, neither as it is nor the other way round.
func TestAWaitingValueIsNotInTheBuiltFile(t *testing.T) {
	t.Parallel()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ inForce, waits bool }{{true, false}, {false, true}} {
		for _, level := range []bool{false, true} {
			req := wire.BuildRequest{ToolVersion: "6.0.3", VersionFrom: wire.VersionManifest, Mark: "m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
				Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{reportEntry("strict", c.inForce, "r")}}}, Own: []wire.File{},
				LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{},
				Shown: []wire.RuleChange{{Rule: "r", Key: "strict", Target: "source", Value: reportEntry("strict", c.waits, "r").Value}}}
			want := `"strict": ` + strconv.FormatBool(c.inForce)
			if level {
				req.Level = []wire.RuleLevel{{Rule: "r", Level: wire.SetReport, Folders: []string{}}}
			}
			got, err := p.Build(req)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range got.Files {
				if f.Role == wire.RoleBuilt && (strings.Contains(f.Text, `"strict"`) == level || !level && !strings.Contains(f.Text, want)) {
					t.Errorf("in force %v, waits %v, at report %v:\n%s", c.inForce, c.waits, level, f.Text)
				}
			}
		}
	}
}

// TestASkipThatTurnsOffTheOptionOfARuleAtReportIsSaid: a rule left out sets its option the other way, and a rule at
// report on that option, or on a member of strict under it, is named. No row where nothing of it is turned off.
func TestASkipThatTurnsOffTheOptionOfARuleAtReportIsSaid(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		option  string // what the row names, none where no row is due
		entries []wire.BuildEntry
	}{
		"a member under strict":      {"noImplicitAny", []wire.BuildEntry{reportEntry("strict", true, "s"), reportEntry("noImplicitAny", true, "r")}},
		"one entry":                  {"noUnusedLocals", []wire.BuildEntry{reportEntry("noUnusedLocals", true, "r", "s")}},
		"two entries of one option":  {"noUnusedLocals", []wire.BuildEntry{reportEntry("noUnusedLocals", true, "s"), reportEntry("noUnusedLocals", true, "r")}},
		"strict at report":           {"", []wire.BuildEntry{reportEntry("strict", true, "r"), reportEntry("noImplicitAny", true, "s")}},
		"no member of strict":        {"", []wire.BuildEntry{reportEntry("strict", true, "s"), reportEntry("noUnusedLocals", true, "r")}},
		"a live rule holds a member": {"", []wire.BuildEntry{reportEntry("strict", true, "s"), reportEntry("noImplicitAny", true, "t"), reportEntry("noImplicitAny", true, "r")}},
	} {
		_, notDone := loadedAt(t, []string{"r"}, []string{"s"}, c.entries...)
		said := slices.DeleteFunc(slices.Clone(notDone), func(n wire.NotDone) bool { return n.What != "level-report" })
		ok := len(said) == 0
		if c.option != "" {
			ok = len(said) == 1 && said[0].Rule == "r" && strings.HasPrefix(said[0].Why, c.option+" ") && strings.Contains(said[0].Why, "a rule left out")
		}
		if !ok {
			t.Errorf("%s: not done %+v", name, notDone)
		}
	}
}
