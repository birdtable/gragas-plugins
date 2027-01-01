package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleAtReportStandsInTheSecondFileAlone: a changed value stands in the built file. The second file is a rule file
// the pinned ast-grep runs as the manifest prints it, with the rules at report and the values that wait and no other.
func TestARuleAtReportStandsInTheSecondFileAlone(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule, value string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Options: wire.Value(`{"language":"TypeScript","message":"no"}`), Rules: []string{rule}}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "0.51.0", Mark: "m",
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("kept", "returns", `{"pattern":"eval($A)"}`), entry("hidden", "unused", `{"pattern":"dodge($A)"}`), entry("live", "stays", `{"pattern":"alert($A)"}`)}}},
		Changed:  []wire.RuleChange{{Rule: "returns", Key: "kept", Target: "source", Value: wire.Value(`{"pattern":"exec($A)"}`)}},
		Shown:    []wire.RuleChange{{Rule: "returns", Key: "kept", Target: "source", Value: wire.Value(`{"pattern":"spawn($A)"}`)}},
		Level:    []wire.RuleLevel{{Rule: "unused", Level: wire.SetReport}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var loaded, shown string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown += f.Text
		} else {
			loaded += f.Text
		}
	}
	if !strings.Contains(loaded, `exec($A)`) || strings.Contains(loaded, `spawn($A)`) || strings.Contains(loaded, `dodge($A)`) {
		t.Errorf("the built file holds the change, and nothing that waits or is at report:\n%s", loaded)
	}
	dir := t.TempDir()
	for name, text := range map[string]string{"second.yml": shown, "a.ts": "exec(1)\nspawn(2)\ndodge(3)\nalert(4)\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found := scan(t, dir, "--rule", "second.yml", "a.ts")
	var ids []string
	for id := range found {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	if !slices.Equal(ids, []string{"hidden", "kept"}) {
		t.Errorf("the second file reports %q, want hidden and kept:\n%s", ids, shown)
	}
}

// TestManifestRunsTheSecondFile: gragas prints the line that runs the rules at report, with {shown} once.
func TestManifestRunsTheSecondFile(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	needs, _ := m["needs"].([]any)
	if wiring["run_line_shown"] != "node_modules/.bin/ast-grep scan --no-ignore hidden --rule {shown}" || !slices.Contains(needs, any("run-line-shown")) {
		t.Errorf("wiring.run_line_shown is %v and needs is %v", wiring["run_line_shown"], needs)
	}
}

// shownBuild is the built file and the second file of a build of packages, and what it could not do.
func shownBuild(t *testing.T, req wire.BuildRequest) (built, shown string, missed []wire.NotDone) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	req.ToolVersion, req.Mark = "0.51.0", "m"
	got, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			if f.Path != shownName {
				t.Errorf("the second file is %s", f.Path)
			}
			shown = f.Text
		} else {
			built = f.Text
		}
	}
	return built, shown, got.NotDone
}

func called(key, pattern string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(`{"pattern":"` + pattern + `($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`), Rules: []string{key}}}
}

// write puts each file under dir.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// TestTheProjectsOwnScanDoesNotLoadTheSecondFile: both files stand in the folder ruleDirs names. The project's scan runs
// the built rules alone, also where the second file holds a rule of the same id with the value that waits.
func TestTheProjectsOwnScanDoesNotLoadTheSecondFile(t *testing.T) {
	for name, req := range map[string]wire.BuildRequest{
		"a rule at report": {
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{called("live", "alert"), called("hidden", "dodge")}}},
			Level:    []wire.RuleLevel{{Rule: "hidden", Level: wire.SetReport}},
		},
		"a waiting value": {
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{called("live", "alert")}}},
			Shown:    []wire.RuleChange{{Rule: "live", Key: "live", Target: "source", Value: wire.Value(`{"pattern":"spawn($A)"}`)}},
		},
	} {
		built, shown, _ := shownBuild(t, req)
		dir := t.TempDir()
		write(t, dir, map[string]string{"sgconfig.yml": "ruleDirs:\n  - rules\n", "rules/" + rulesFile: built, "rules/" + shownName: shown, "a.ts": "alert(1)\ndodge(2)\nspawn(3)\n"})
		found := scan(t, dir)
		if len(found) != 1 || found["live"].RuleID != "live" {
			t.Errorf("%s: the project's scan reports %v", name, found)
		}
	}
}

// TestTheSecondFileKeepsARuleOutOfAFolderThatLacksIt: the root holds a rule at report and a package below does not.
func TestTheSecondFileKeepsARuleOutOfAFolderThatLacksIt(t *testing.T) {
	_, shown, _ := shownBuild(t, wire.BuildRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{called("hidden", "dodge")}}, {Folder: "apps/web", Entries: []wire.BuildEntry{called("live", "alert")}}},
		Level:    []wire.RuleLevel{{Rule: "hidden", Level: wire.SetReport}},
	})
	dir := t.TempDir()
	write(t, dir, map[string]string{"second.yml": shown, "apps/web/a.ts": "dodge(1)\n"})
	if found := scan(t, dir, "--rule", "second.yml", "."); len(found) != 0 {
		t.Errorf("a rule is reported where it does not hold: %v\n%s", found, shown)
	}
	write(t, dir, map[string]string{"a.ts": "dodge(1)\n"})
	if found := scan(t, dir, "--rule", "second.yml", "."); len(found) != 1 {
		t.Errorf("the rule is not reported where it holds: %v\n%s", found, shown)
	}
}

// TestAWaitingValueTheSecondFileCannotHoldIsSaid: one file holds one value of an id, so a value that waits for one folder
// of two is in neither file, and that is said of the second file alone.
func TestAWaitingValueTheSecondFileCannotHoldIsSaid(t *testing.T) {
	entries := []wire.BuildEntry{called("live", "alert")}
	_, _, missed := shownBuild(t, wire.BuildRequest{
		Packages: []wire.BuildPackage{{Folder: "a", Entries: entries}, {Folder: "b", Entries: entries}},
		Level:    []wire.RuleLevel{{Rule: "live", Level: wire.SetReport}},
		Shown:    []wire.RuleChange{{Rule: "live", Key: "live", Target: "source", Value: wire.Value(`{"pattern":"spawn($A)"}`), Folders: []string{"a"}}},
	})
	if len(missed) != 1 || missed[0].Rule != "live" || missed[0].What != "level-report" {
		t.Errorf("not_done = %+v", missed)
	}
}
