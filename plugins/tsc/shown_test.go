package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleAtReportStandsInTheSecondFileAlone: a changed value stands in the built file, and a rule at report stands in
// the second file and in no file a run loads.
func TestARuleAtReportStandsInTheSecondFileAlone(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule, value, options string) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{rule}}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	got, err := Tsc{p}.Build(wire.BuildRequest{
		ToolVersion: "6.0.3", Mark: "m",
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("noImplicitReturns", "returns", "true", ""), entry("noUnusedLocals", "unused", "true", "")}}},
		Changed:  []wire.RuleChange{{Rule: "returns", Key: "noImplicitReturns", Target: "source", Value: wire.Value(`false`)}},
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
	if !strings.Contains(loaded, `"noImplicitReturns": false`) {
		t.Errorf("the changed value is not in a built file:\n%s", loaded)
	}
	if !strings.Contains(shown, "--noUnusedLocals true") || strings.Contains(shown, "noImplicitReturns") || strings.Contains(loaded, `"noUnusedLocals": true`) {
		t.Errorf("the rule at report: shown %q, loaded\n%s", shown, loaded)
	}
}

// TestTheSecondFileIsAResponseFileForEachPackage: the report and waiting options of a package stand on tsc's command
// line, over the package's own tsconfig.json, and what a command line cannot set is named.
func TestTheSecondFileIsAResponseFileForEachPackage(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, value, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{rule}}}
	}
	got, err := Tsc{p}.Build(wire.BuildRequest{
		ToolVersion: "6.0.3", Mark: "m",
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry("noImplicitReturns", "true", "returns")}},
			{Folder: "apps/a b", Entries: []wire.BuildEntry{
				entry("allowUnreachableCode", "true", "reach"), entry("lib", `["es2022","dom"]`, "libs"),
				entry("noUnusedLocals", "true", "unused"), entry("paths", `{"a/*":["b/*"]}`, "paths"),
			}},
		},
		Level: []wire.RuleLevel{{Rule: "libs", Level: wire.SetReport}, {Rule: "unused", Level: wire.SetReport}, {Rule: "paths", Level: wire.SetReport}},
		Shown: []wire.RuleChange{{Rule: "reach", Key: "allowUnreachableCode", Target: "source", Value: wire.Value("false")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var shown []wire.BuiltFile
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown = append(shown, f)
		}
	}
	want := `-p "apps/a b/tsconfig.json" --allowUnreachableCode false --lib es2022,dom --noUnusedLocals true --incremental false --composite false` + "\n"
	if len(shown) != 1 || shown[0].Path != "apps/a b/tsc.shown.rsp" || shown[0].Text != want {
		t.Errorf("the second files are %+v, want one that holds %q", shown, want)
	}
	if !slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.Rule == "paths" && n.What == "level-report" }) {
		t.Errorf("not_done does not name the option tsc takes in a config alone: %+v", got.NotDone)
	}
}

// TestManifestRunsTheSecondFile: gragas prints the line that runs the rules at report, with {shown} once.
func TestManifestRunsTheSecondFile(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	needs, _ := m["needs"].([]any)
	if wiring["run_line_shown"] != "node_modules/.bin/tsc --noEmit @{shown}" || !slices.Contains(needs, any("run-line-shown")) {
		t.Errorf("wiring.run_line_shown is %v and needs is %v", wiring["run_line_shown"], needs)
	}
}
