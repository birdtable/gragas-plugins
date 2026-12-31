package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheSecondFileIsAConfigOfWhatWaits: eslint.shown.mjs is a config of the rules at report and the values that wait,
// and no other rule, and what it imports is required.
func TestTheSecondFileIsAConfigOfWhatWaits(t *testing.T) {
	entry := func(key, value, rule string) packageEntry {
		return ofPackage(key, wire.Value(value), nil, []string{rule})
	}
	got, err := buildPlugin(t).Build(wire.BuildRequest{
		ToolVersion: "10.16.0", Mark: "m",
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{
			entry("complexity", "10", "size"),
			ofPackage(scopeMark+"typescript-eslint/no-explicit-any", nil, nil, []string{"any"}),
			ofPackage("no-var", nil, nil, []string{"vars"}),
		}}},
		Level: []levelled{{Rule: "any", Level: levelReport, Folders: []string{}}},
		Shown: []changedValue{{Rule: "size", Key: "complexity", Target: "source", Value: wire.Value("7"), Folders: []string{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var loaded, shown string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			if f.Path != "eslint.shown.mjs" {
				t.Errorf("the second file is %s", f.Path)
			}
			shown = f.Text
		} else {
			loaded = f.Text
		}
	}
	for _, want := range []string{"export default", "from \"typescript-eslint\"", "no-explicit-any", "7"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the second file lacks %q:\n%s", want, shown)
		}
	}
	if strings.Contains(shown, "no-var") {
		t.Errorf("the second file holds a rule that neither waits nor is at report:\n%s", shown)
	}
	if strings.Contains(loaded, "no-explicit-any") || !strings.Contains(loaded, "no-var") {
		t.Errorf("the built file:\n%s", loaded)
	}
	// the built file imports nothing for the rule at report, so the second file is why the package is required
	if len(got.Requires) != 1 || got.Requires[0].Name != "typescript-eslint" || !slices.Equal(got.Requires[0].Rules, []string{"any"}) {
		t.Errorf("requires = %+v", got.Requires)
	}
}

// TestManifestRunsTheSecondFile: gragas prints the line that runs the rules at report, with {shown} once.
func TestManifestRunsTheSecondFile(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	needs, _ := m["needs"].([]any)
	if wiring["run_line_shown"] != "node_modules/.bin/eslint --config {shown} ." || !slices.Contains(needs, any("run-line-shown")) {
		t.Errorf("wiring.run_line_shown is %v and needs is %v", wiring["run_line_shown"], needs)
	}
}
