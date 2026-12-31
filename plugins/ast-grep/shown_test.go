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
	if wiring["run_line_shown"] != "node_modules/.bin/ast-grep scan --rule {shown}" || !slices.Contains(needs, any("run-line-shown")) {
		t.Errorf("wiring.run_line_shown is %v and needs is %v", wiring["run_line_shown"], needs)
	}
}
