package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestARuleIsReadByItsLevel(t *testing.T) {
	t.Parallel()
	rules, err := resolved([]byte(`{"rules":{"a":[0],"b":[1,"never"],"c":[2,"always",72]}}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		on       bool
		severity wire.Severity
	}{"a": {false, ""}, "b": {true, wire.SeverityWarning}, "c": {true, wire.SeverityError}} {
		e, err := entryOf(name, rules[name])
		if err != nil || e.On != want.on || e.Severity != want.severity {
			t.Errorf("%s: %+v, %v", name, e, err)
		}
	}
	if _, err := resolved([]byte(`{}`)); err == nil {
		t.Error("a document with no rules was read")
	}
	if _, err := resolved([]byte(`{"rules":{},"ignores":[null]}`)); err == nil {
		t.Error("a config that sets ignores was read")
	}
}

// TestBuild: one file at the root with body-empty, the line that names it, and what a folder asks in not_done.
func TestBuild(t *testing.T) {
	t.Parallel()
	bound := func(severity wire.Severity, trial bool) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: entry, Target: "source", Severity: severity, Trial: trial,
			Value: wire.Value(`["never"]`), Rules: []string{"r.1"}}}
	}
	file := func(level string) string {
		return "{\n  \"rules\": {\n    \"body-empty\": [" + level + ", \"never\"]\n  }\n}\n"
	}
	for name, c := range map[string]struct {
		req    wire.BuildRequest
		e      wire.BuildEntry
		text   string
		missed []string
	}{
		"error":                {wire.BuildRequest{}, bound(wire.SeverityError, false), file("2"), nil},
		"on trial":             {wire.BuildRequest{}, bound(wire.SeverityError, true), file("1"), nil},
		"left out":             {wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r.1"}}}, bound(wire.SeverityError, false), "{\n  \"rules\": {}\n}\n", nil},
		"left out of a folder": {wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r.1", Folders: []string{"lib"}}}}, bound(wire.SeverityError, false), file("2"), []string{"leave-out-folder"}},
		"at warn":              {wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "r.1", Level: wire.SetWarn}}}, bound(wire.SeverityError, false), file("1"), nil},
	} {
		c.req.Packages = []wire.BuildPackage{{Entries: []wire.BuildEntry{c.e}}}
		got, err := Commitlint{}.Build(c.req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text, missed := "", []string(nil)
		if len(got.Files) > 0 {
			text = got.Files[0].Text
		}
		for _, d := range got.NotDone {
			missed = append(missed, d.What)
		}
		if text != c.text || !slices.Equal(missed, c.missed) || strings.Contains(c.text, entry) != (len(got.Lines) == 1) {
			t.Errorf("%s: %q, not done %v, lines %+v", name, text, missed, got.Lines)
		}
	}
}

// TestTheBuiltFileIsPlaced: a config that extends the built file is printed with that file read in, and the built
// file alone is named to commitlint.
func TestTheBuiltFileIsPlaced(t *testing.T) {
	t.Parallel()
	conf := func(p, data string) []wire.Config {
		return []wire.Config{{Path: p, Data: &wire.Bytes{Data: []byte(data)}}}
	}
	plan := func(c []wire.Config) []wire.Step {
		got, err := Commitlint{}.Plan(wire.PlanRequest{For: wire.ForConfig, Target: "source", Config: c})
		if err != nil {
			t.Fatal(err)
		}
		return got.Steps
	}
	own := plan(conf(".commitlintrc.json", `{"extends":["./.gragas/presets/commitlint/.commitlintrc.json"]}`))
	if len(own) != 2 || own[0].Read == nil || own[0].Read.Glob != builtPath {
		t.Errorf("a config that extends it: %+v", own)
	}
	alone := plan(conf(builtPath, `{"rules":{}}`))
	if len(alone) != 1 || !slices.Contains(alone[0].Run.Argv, "--config") {
		t.Errorf("the built file alone: %+v", alone)
	}
}

func TestAConfigThatNamesAnotherFileIsNotRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path, data string
		read       bool
	}{
		"json":              {".commitlintrc.json", `{"extends":["@commitlint/config-conventional"]}`, true},
		"yaml":              {".commitlintrc.yml", "extends:\n  - '@commitlint/config-conventional'\n", true},
		"a script":          {"commitlint.config.js", `export default { extends: ["@commitlint/config-conventional"] }`, true},
		"no commitlint key": {"package.json", `{"name":"x"}`, true},
		"a script's import": {"commitlint.config.mjs", `import base from "./base.mjs"; export default base`, false},
		"a local extends":   {".commitlintrc.json", `{"extends":"./x.js"}`, false},
		"a local yaml":      {".commitlintrc", "parserPreset:\n  path: ../preset.js\n", false},
		"a local plugin":    {"package.json", `{"commitlint":{"plugins":["../p"]}}`, false},
		"an import":         {".commitlintrc.json", `{"$import":"./x.json"}`, false},
		"no mapping":        {".commitlintrc.json", `[1]`, false},
	} {
		if got := elsewhere(c.path, []byte(c.data)); (got == "") != c.read {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestARunReadsItsConfigBeforeItsMessages(t *testing.T) {
	t.Parallel()
	ran := func(out string) wire.Result {
		exit := 0
		return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(out)}}
	}
	config := ran(`{"rules":{}}`)
	clean := ran(`{"valid":true,"results":[{"errors":[],"warnings":[]}]}`)
	for name, c := range map[string]struct {
		have            []wire.Result
		ran, unreadable bool
	}{
		"clean":            {[]wire.Result{config, clean}, true, false},
		"it sets ignores":  {[]wire.Result{ran(`{"rules":{},"ignores":[null]}`), clean}, false, false},
		"one run short":    {[]wire.Result{config}, false, true},
		"one run too many": {[]wire.Result{config, clean, clean}, false, true},
	} {
		got, err := Commitlint{}.Findings(wire.FindingsRequest{Fixtures: []string{"msg"}, Have: c.have})
		if got.Ran != c.ran || (err != nil) != c.unreadable {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestAReportIsReadByItsExit(t *testing.T) {
	t.Parallel()
	clean := `{"valid":true,"results":[{"errors":[],"warnings":[]}]}`
	bad := `{"valid":false,"results":[{"errors":[{"level":2,"name":"body-empty","message":"body may not be empty"}],"warnings":[]}]}`
	for name, c := range map[string]struct {
		exit int
		out  string
		ran  bool
	}{
		"clean":          {0, clean, true},
		"findings":       {1, bad, true},
		"a missed exit":  {9, clean, false},
		"no report":      {1, "Error: Cannot find module", false},
		"a clean exit 1": {1, clean, false},
	} {
		run := wire.Result{Kind: wire.KindRun, Exit: &c.exit, Stdout: &wire.Bytes{Data: []byte(c.out)}}
		if _, ran := reportOf(run); ran != c.ran {
			t.Errorf("%s: ran %v", name, ran)
		}
	}
}

// TestNoStepPlacesAFileThatIsThere: gragas runs every step of a read in one scratch folder, which holds the config
// set and the fixtures, and refuses a step that places a file where one is, one an earlier step placed among them.
func TestNoStepPlacesAFileThatIsThere(t *testing.T) {
	t.Parallel()
	config := []wire.Config{{Path: ".commitlintrc.json", Data: &wire.Bytes{Data: []byte(`{"rules":{}}`)}}}
	message := func(p string) wire.Result {
		return wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: p, Data: wire.Bytes{Data: []byte("feat: a thing\n")}}}}
	}
	for _, req := range []wire.PlanRequest{
		{For: wire.ForConfig, Target: "source", Config: config},
		{For: wire.ForRun, Target: "source", Config: config, Fixtures: []string{"a.txt", "b.txt"}, Round: 1,
			Have: []wire.Result{message("a.txt"), message("b.txt")}},
	} {
		got, err := Commitlint{}.Plan(req)
		if err != nil {
			t.Fatal(err)
		}
		there := map[string]bool{config[0].Path: true, "a.txt": true, "b.txt": true}
		for i, s := range got.Steps {
			if s.Run == nil {
				continue
			}
			for _, f := range s.Run.Place {
				if there[f.Path] {
					t.Errorf("a %s plan, step %d, places %s where a file is", req.For, i, f.Path)
				}
				there[f.Path] = true
			}
		}
	}
}

// TestAMessageWithTheFormattersNameIsRefused: the run places a file of that name.
func TestAMessageWithTheFormattersNameIsRefused(t *testing.T) {
	t.Parallel()
	_, err := Commitlint{}.Plan(wire.PlanRequest{For: wire.ForRun, Target: "source", Fixtures: []string{formatterName}})
	if err == nil {
		t.Error("the plan was made")
	}
}
