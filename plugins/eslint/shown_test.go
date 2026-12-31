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

// TestTheSecondFileReportsNoCommentAsUnused: the rules that are enforced are not in the second file, so a disable
// comment for one of them would read as unused. The setting stands before every object that sets one, so that an entry
// of it that waits holds over it, and the built file does not hold it.
func TestTheSecondFileReportsNoCommentAsUnused(t *testing.T) {
	got, err := buildPlugin(t).Build(wire.BuildRequest{
		ToolVersion: "10.16.0", Mark: "m",
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars"}), ofPackage("no-alert", nil, nil, []string{"alerts"})}}},
		Level:    []levelled{{Rule: "alerts", Level: levelReport, Folders: []string{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		off := strings.Index(f.Text, `"reportUnusedDisableDirectives": "off"`)
		if f.Role != wire.RoleShown && off >= 0 || f.Role == wire.RoleShown && (off < 0 || off > strings.Index(f.Text, "no-alert")) {
			t.Errorf("%s:\n%s", f.Path, f.Text)
		}
	}
}

// TestWhatTheSecondBuildCannotDoIsSaid: a value waits for one rule of an entry whose other rule is at report, and the
// second file holds one value for both.
func TestWhatTheSecondBuildCannotDoIsSaid(t *testing.T) {
	got, err := buildPlugin(t).Build(wire.BuildRequest{
		ToolVersion: "10.16.0", Mark: "m",
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{ofPackage("complexity", wire.Value("10"), nil, []string{"size", "depth"})}}},
		Level:    []levelled{{Rule: "depth", Level: levelReport, Folders: []string{}}},
		Shown:    []changedValue{{Rule: "size", Key: "complexity", Target: "source", Value: wire.Value("7"), Folders: []string{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.Rule == "depth" && n.What == "level-report" }) ||
		slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.What == "change" }) {
		t.Errorf("not_done = %+v", got.NotDone)
	}
}

// TestTheSecondFileRegistersTheBuiltFilesPlugins: a disable comment for an enforced rule of a plugin is an error to
// ESLint where the config lacks the plugin. The second file registers it and sets no rule of it, and requires no more.
func TestTheSecondFileRegistersTheBuiltFilesPlugins(t *testing.T) {
	got, err := buildPlugin(t).Build(wire.BuildRequest{
		ToolVersion: "10.16.0", Mark: "m",
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{
			ofPackage(scopeMark+"typescript-eslint/no-explicit-any", nil, nil, []string{"any"}),
			ofPackage("no-alert", nil, nil, []string{"alerts"}),
		}}},
		Level: []levelled{{Rule: "alerts", Level: levelReport, Folders: []string{}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var shown string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown = f.Text
		}
	}
	for _, want := range []string{"from \"typescript-eslint\"", "\"" + scopeMark + "typescript-eslint\": tseslint.plugin"} {
		if !strings.Contains(shown, want) {
			t.Errorf("the second file lacks %q:\n%s", want, shown)
		}
	}
	if strings.Contains(shown, "no-explicit-any") {
		t.Errorf("the second file sets the enforced rule:\n%s", shown)
	}
	if len(got.Requires) != 1 || got.Requires[0].Name != "typescript-eslint" || !slices.Equal(got.Requires[0].Rules, []string{"any"}) {
		t.Errorf("requires = %+v", got.Requires)
	}
}
