package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAFileTheBuildLeavesOutDidNotRun: the tool does not read a file whose build line or name leaves it out of the
// build, and prints nothing for it, so a run that names one is not a clean one. The system of the run is not known to
// the plugin, so a line or a name that turns on it is refused too.
func TestAFileTheBuildLeavesOutDidNotRun(t *testing.T) {
	const plain = "package a\n"
	line := func(expr string) string { return "// Copyright.\n\n//go:build " + expr + "\n\npackage a\n" }
	for _, c := range []struct {
		name, file, text, config string
		ran                      bool
	}{
		{"no build line", "a/x.go", plain, "", true},
		{"an unset tag", "a/x.go", line("integration"), "", false},
		{"a set tag", "a/x.go", line("integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, true},
		{"a set tag, written as one string", "a/x.go", line("e2e && integration"), `{"version":"2","Run":{"Build-Tags":"integration,e2e"}}`, true},
		{"a tag turned down that is unset", "a/x.go", line("!integration"), "", true},
		{"a tag turned down that is set", "a/x.go", line("!integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, false},
		{"ignore", "a/x.go", line("ignore"), "", false},
		{"a system", "a/x.go", line("linux"), "", false},
		{"a system turned down", "a/x.go", line("!windows"), "", false},
		{"a system or a set tag", "a/x.go", line("linux || integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, true},
		{"an old line", "a/x.go", "// +build integration\n\npackage a\n", "", false},
		{"after a block comment", "a/x.go", "/*\nCopyright.\n*/\n\n//go:build integration\n\npackage a\n", "", false},
		{"a line below the package clause", "a/x.go", "package a\n\n//go:build integration\n", "", true},
		{"a line that does not parse", "a/x.go", line("&&"), "", false},
		{"a windows name", "a/x_windows.go", plain, "", false},
		{"an arch test name", "a/x_arm64_test.go", plain, "", false},
		{"a name that is a system alone", "a/windows.go", plain, "", true},
		{"a windows name, the tag set", "a/x_windows.go", plain, `{"version":"2","run":{"build-tags":["windows"]}}`, true},
		{"a test file", "a/x_test.go", plain, "", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := c.config
			if config == "" {
				config = noConfig
			}
			read := wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: c.file, Data: wire.Bytes{Data: []byte(c.text)}}}}
			got, err := newTest(t).Findings(wire.FindingsRequest{
				Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Config: []wire.Config{cfg(".golangci.yml", config)}, Have: []wire.Result{read, ran(1, 0, "")}},
				Fixtures: []string{c.file},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || !c.ran && !strings.HasPrefix(got.Why, c.file+": ") {
				t.Fatalf("ran %v (%q), want %v", got.Ran, got.Why, c.ran)
			}
		})
	}
}

// TestANamedFileThatWasNotReadDidNotRun: with no bytes its build line cannot be judged.
func TestANamedFileThatWasNotReadDidNotRun(t *testing.T) {
	got, err := newTest(t).Findings(wire.FindingsRequest{
		Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Have: []wire.Result{ran(0, 0, "")}},
		Fixtures: []string{"a/x.go"},
	})
	if err != nil || got.Ran || !strings.HasPrefix(got.Why, "a/x.go: ") {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestEveryRuleOfAnEntryThatIsNotDoneIsNamed: what cannot be done for an entry of two rules stands in not_done under
// each, whichever step finds it. Planted failure: the entry's first rule named alone.
func TestEveryRuleOfAnEntryThatIsNotDoneIsNamed(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(options string, files, exempt []string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "funlen", Target: "source", Severity: "error", Rules: rules, Options: []byte(options)}, Files: files, Exempt: exempt}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry(`{"lines":80}`, nil, nil, "a", "b")}},
			{Folder: "sub", Entries: []wire.BuildEntry{entry(`{"lines":60}`, []string{"other/*.go"}, []string{"sub/gen/**"}, "c", "d")}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	named := map[string][]string{}
	for _, n := range got.NotDone {
		named[n.What] = append(named[n.What], n.Rule)
	}
	want := map[string][]string{"change-folder": {"a", "b", "c", "d"}, "files": {"c", "d"}, "exempt": {"c", "d"}}
	for what := range named {
		slices.Sort(named[what])
	}
	if !reflect.DeepEqual(named, want) {
		t.Errorf("not done = %v, want %v", named, want)
	}
}

// TestARuleThatStaysReportedIsSaid: a warning level that cannot be written names every rule of the use, and a use whose
// every rule is left out, on files where its linter stays on for another use, is named too.
func TestARuleThatStaysReportedIsSaid(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(severity wire.Severity, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: severity, Rules: rules}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{
			// one package binds the linter three times over
			{Folder: "", Entries: []wire.BuildEntry{entry("error", "a"), entry("warning", "b", "c"), entry("error", "d")}},
		},
		LeftOut: []wire.RuleLeftOut{{Rule: "d"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	named := map[string][]string{}
	for _, n := range got.NotDone {
		named[n.What] = append(named[n.What], n.Rule)
	}
	want := map[string][]string{"level-warn": {"b", "c"}, "leave-out": {"d"}}
	if !reflect.DeepEqual(named, want) {
		t.Errorf("not done = %v, want %v", named, want)
	}
}

// TestTheProjectsOwnFileCannotBringACustomLinter: the built file would load its code.
func TestTheProjectsOwnFileCannotBringACustomLinter(t *testing.T) {
	t.Parallel()
	for _, lines := range []string{
		"linters:\n  settings:\n    custom:\n      mine:\n        type: module\n",
		"linters.settings.custom.mine.type: module\n",
		"Linters:\n  Settings:\n    Custom:\n      mine: {}\n",
		"linters:\n  settings:\n    custom: mine\n",
	} {
		_, err := own(t, []byte("{\"version\": \"2\"}\n"), []byte(lines))
		if err == nil || !strings.Contains(err.Error(), "custom") {
			t.Errorf("%q: err = %v, want a refusal that names the custom linter", lines, err)
		}
	}
	// an empty mapping names none
	if _, err := own(t, []byte("{\"version\": \"2\"}\n"), []byte("linters:\n  settings:\n    custom: {}\n")); err != nil {
		t.Errorf("an empty custom: %v", err)
	}
}

// TestAFileBelongsToItsDeepestPackage: a linter a nested package lacks is left out there by a path row, one it has at
// another level gets its own level, and where a row would take a folder below that has it, the rules are named.
func TestAFileBelongsToItsDeepestPackage(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(severity wire.Severity, rule string) []wire.BuildEntry {
		return []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: severity, Rules: []string{rule}}}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: entry("error", "a")},
			{Folder: "lacks"},
			{Folder: "lower", Entries: entry("warning", "b")},
			{Folder: "deep"},
			{Folder: "deep/has", Entries: entry("error", "c")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var built struct {
		Linters struct {
			Exclusions struct {
				Rules []map[string]any `json:"rules"`
			} `json:"exclusions"`
		} `json:"linters"`
		Severity struct {
			Rules []map[string]any `json:"rules"`
		} `json:"severity"`
	}
	if err := json.Unmarshal([]byte(got.Files[0].Text), &built); err != nil {
		t.Fatal(err)
	}
	said := func(rows []map[string]any) string { b, _ := json.Marshal(rows); return string(b) }
	if rows := said(built.Linters.Exclusions.Rules); !strings.Contains(rows, "lacks/") || strings.Contains(rows, "deep") {
		t.Errorf("exclusion rows = %s, want one that leaves out lacks/ and none for deep/", rows)
	}
	if rows := said(built.Severity.Rules); !strings.Contains(rows, "lower/") {
		t.Errorf("severity rows = %s, want one for lower/", rows)
	}
	want := []wire.NotDone{
		{Rule: "a", What: "leave-out", Folders: []string{"deep"}, Why: "errcheck is not bound here, and a row for this folder would take the folders below that bind it"},
		{Rule: "b", What: "the warning level", Folders: []string{"lower"}, Why: "errcheck: golangci-lint has one exit code for any finding, so a warning fails the run as an error does"},
	}
	if !reflect.DeepEqual(got.NotDone, want) {
		t.Errorf("not done = %+v, want %+v", got.NotDone, want)
	}
}

// TestAWarningDoesNotTakeAnErrorThatHoldsFromAbove: the use that governs a folder can stand above it, so no row
// makes a warning there of the error another entry of the root holds.
func TestAWarningDoesNotTakeAnErrorThatHoldsFromAbove(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: "error", Rules: []string{rule}}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry("a"), entry("b")}}},
		Level:       []wire.RuleLevel{{Rule: "a", Level: wire.SetWarn, Folders: []string{"apps/web"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.NotDone{{Rule: "a", What: "level-warn", Folders: []string{"apps/web"}, Why: "errcheck is an error for another rule on the same files"}}
	if !reflect.DeepEqual(got.NotDone, want) {
		t.Errorf("not done = %+v, want %+v", got.NotDone, want)
	}
}

// TestAnErrorBelowAWarningHasItsRowFirst: the first severity row that matches wins, so the packages below a warning
// that hold the linter at error stand before it, and a warning further down before them.
func TestAnErrorBelowAWarningHasItsRowFirst(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(severity wire.Severity, rule string) []wire.BuildEntry {
		return []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: severity, Rules: []string{rule}}}}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: entry("warning", "a")},
			{Folder: "lower", Entries: entry("error", "b")},
			{Folder: "lower/deeper", Entries: entry("warning", "c")},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	var built struct {
		Severity struct {
			Rules []struct{ Path, Severity string } `json:"rules"`
		} `json:"severity"`
	}
	if err := json.Unmarshal([]byte(got.Files[0].Text), &built); err != nil {
		t.Fatal(err)
	}
	rows := built.Severity.Rules
	var said []string
	for _, n := range got.NotDone {
		said = append(said, n.What+" "+n.Rule+" "+strings.Join(n.Folders, ","))
	}
	if len(rows) != 3 || !slices.Equal(said, []string{"the warning level a ", "the warning level c lower/deeper"}) {
		t.Fatalf("severity rows = %+v, not done = %q, want three rows and the two warnings said", rows, said)
	}
	for i, want := range []struct{ folder, severity string }{{"lower/deeper/", "warning"}, {"lower/", "error"}, {"", "warning"}} {
		if !strings.Contains(rows[i].Path, want.folder) || rows[i].Severity != want.severity {
			t.Errorf("row %d = %+v, want %s on %q", i, rows[i], want.severity, want.folder)
		}
	}
}

// TestAWarningSaysItFailsTheRun: severity.default is error, so a linter no use holds as an error has its row
// too, and not_done says that a warning fails the run. A trial rule is not such a use: a warning fails a run of golangci-lint as
// an error does, so the adapter names no warning level: the trial entry is written at the level it is bound at, and not_done
// says it fails as an error (S53).
func TestAWarningSaysItFailsTheRun(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	for level, entry := range map[string]wire.PresetEntry{
		"warning": {Key: "errcheck", Target: "source", Severity: "warning", Rules: []string{"a"}},
		"error":   {Key: "errcheck", Target: "source", Severity: "error", Trial: true, Rules: []string{"a"}},
	} {
		got, err := p.Build(wire.BuildRequest{
			ToolVersion: "2.15.0",
			Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{{PresetEntry: entry}}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		text, other := got.Files[0].Text, map[string]string{"warning": "error", "error": "warning"}[level]
		// severity.default is error, so an error has no row of its own.
		held := !strings.Contains(text, `"severity": "`+other+`"`)
		if level == "warning" {
			held = strings.Contains(text, `"severity": "warning"`)
		}
		said := len(got.NotDone) == 1 && got.NotDone[0].Rule == "a" && got.NotDone[0].What == "the warning level"
		if !held || !said {
			t.Errorf("%s: not done = %+v, built = %s", level, got.NotDone, text)
		}
	}
}

// TestAWarningBesideAnErrorIsSaidWhereItIsWritten: a linter that is an error elsewhere says the warning only of the
// folder whose row the built file holds, whether the binding or the project's own word made it one, and once. On the
// same files the error wins and the row that says so stands alone.
func TestAWarningBesideAnErrorIsSaidWhereItIsWritten(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(severity wire.Severity, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: severity, Rules: []string{rule}}}
	}
	warnA := []wire.RuleLevel{{Rule: "a", Level: wire.SetWarn, Folders: []string{"sub"}}}
	for name, one := range map[string]struct {
		packages []wire.BuildPackage
		level    []wire.RuleLevel
		want     []string
	}{
		"another folder": {packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry("error", "a")}},
			{Folder: "sub", Entries: []wire.BuildEntry{entry("warning", "b")}},
		}, want: []string{"the warning level b sub"}},
		"the project's word": {packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry("error", "a")}},
		}, level: warnA, want: []string{"the warning level a sub"}},
		"bound and the project's word": {packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry("error", "b")}},
			{Folder: "sub", Entries: []wire.BuildEntry{entry("warning", "a")}},
		}, level: warnA, want: []string{"the warning level a sub"}},
		"the same files": {packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry("error", "a"), entry("warning", "b")}},
		}, want: []string{"level-warn b "}},
	} {
		got, err := p.Build(wire.BuildRequest{
			ToolVersion: "2.15.0",
			Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
			Packages:    one.packages,
			Level:       one.level,
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, n := range got.NotDone {
			said = append(said, n.What+" "+n.Rule+" "+strings.Join(n.Folders, ","))
		}
		if !slices.Equal(said, one.want) {
			t.Errorf("%s: not done = %q, want %q", name, said, one.want)
		}
	}
}
