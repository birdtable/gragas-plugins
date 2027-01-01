package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func conf(text string) []wire.Config {
	return []wire.Config{{Path: ".gragas/presets/danger/rules.json", Data: &wire.Bytes{Data: []byte(text)}}}
}

func planOf(round int, fixture, text string) (wire.PlanResponse, error) {
	return Danger{}.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{Have: []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: fixture, Data: wire.Bytes{Data: []byte(text)}}}}}},
		For:      wire.ForRun, Target: "config", Round: round, Fixtures: []string{fixture},
	})
}

// TestAPlanRunsDangerOverTheExample: the base it names is a full name of its own repository, and the rule file lies
// below node_modules.
func TestAPlanRunsDangerOverTheExample(t *testing.T) {
	out, err := planOf(1, "package.json", "{}\n---\n{\"dependencies\":{}}\n")
	if err != nil {
		t.Fatal(err)
	}
	run := out.Steps[0].Run
	_, base, err := repository(map[string]string{"package.json": "{}\n"}, map[string]string{"package.json": "{\"dependencies\":{}}\n"})
	if err != nil || len(base) != 40 {
		t.Fatal(base, err)
	}
	want := []string{"local", "--base", base, "--failOnErrors", "--outputJSON", "--dangerfile", "node_modules/gragas-danger/dangerfile.js"}
	if !slices.Equal(run.Argv, want) {
		t.Errorf("danger runs with %v", run.Argv)
	}
	if !slices.ContainsFunc(run.Place, func(f wire.File) bool { return f.Path == rulePath }) {
		t.Error("the rule file is not placed")
	}
	for _, bad := range []string{"node_modules/x/package.json", "../package.json", "a/.git/package.json", "*.json"} {
		if _, err := planOf(1, bad, "{}\n---\n{}\n"); err == nil {
			t.Errorf("%s is planned", bad)
		}
	}
	if _, err := planOf(1, "package.json", "{}\n"); err == nil {
		t.Error("an example of one document is planned")
	}
}

// TestTheBuiltFileSetsTheRulesAndTheirLevel: build writes what entries and findings read back.
func TestTheBuiltFileSetsTheRulesAndTheirLevel(t *testing.T) {
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "supply.bumps.1", Target: "config", Severity: wire.SeverityWarning, Rules: []string{"supply.bumps.1"}}}
	out, err := Danger{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}}})
	// A project's run does not read the level, so a warning is named as not done.
	if err != nil || len(out.Files) != 3 || len(out.NotDone) != 1 || out.NotDone[0].What != "level" {
		t.Fatalf("%+v %v", out, err)
	}
	planned, err := planOf(1, "package.json", "{}\n---\n{}\n")
	if err != nil {
		t.Fatal(err)
	}
	// The proof runs the bytes build writes, and the other placed files say no setting.
	if !slices.ContainsFunc(planned.Steps[0].Run.Place, func(f wire.File) bool {
		return f.Path == rulePath && string(f.Data.Data) == out.Files[1].Text
	}) {
		t.Error("the proof places no rule file that is the built one")
	}
	placed := append(conf(out.Files[0].Text), wire.Config{Path: ".gragas/presets/danger/run.sh", Data: &wire.Bytes{Data: []byte(out.Files[2].Text)}})
	if read, err := (Danger{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: placed}, Target: "config"}); err != nil || len(read.Entries) != 1 {
		t.Errorf("with the script beside the rules: %+v %v", read, err)
	}
	// gragas reads a project's rules from the script alone.
	alone := func(text string) (wire.EntriesResponse, error) {
		return (Danger{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: []wire.Config{{
			Path: ".gragas/presets/danger/run.sh", Data: &wire.Bytes{Data: []byte(text)}}}}, Target: "config"})
	}
	if read, err := alone(out.Files[2].Text); err != nil || len(read.Entries) != 1 || read.Entries[0].Key != "supply.bumps.1" || read.Entries[0].Severity != "warning" {
		t.Errorf("from the script alone: %+v %v", read, err)
	}
	if read, err := alone(out.Files[2].Text + "exit 0\n"); err == nil {
		t.Errorf("an edited script reads as %+v", read)
	}
	off := entry
	off.Off = true
	unsaid, err := Danger{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{off}}}})
	if err != nil || len(unsaid.NotDone) != 1 || unsaid.NotDone[0].What != "leave-out" {
		t.Errorf("a rule that is off: %+v %v", unsaid.NotDone, err)
	}
	back, err := Danger{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(out.Files[0].Text)}, Target: "config"})
	if err != nil || len(back.Entries) != 1 || back.Entries[0].Severity != wire.SeverityWarning {
		t.Fatalf("%+v %v", back, err)
	}
	exit := 1
	report := `{"fails":[{"message":"supply.bumps.1: x","file":"package.json","line":1}],"warnings":[]}`
	found, err := Danger{}.Findings(wire.FindingsRequest{
		Gathered: wire.Gathered{Config: conf(out.Files[0].Text), Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(report)}}}},
		Fixtures: []string{"package.json"},
	})
	if err != nil || !found.Ran || len(found.Findings) != 1 || found.Findings[0].Severity != wire.SeverityWarning {
		t.Errorf("%+v %v", found, err)
	}
}
