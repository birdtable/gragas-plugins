package main

import (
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

func TestThePresetIsBodyEmptyNever(t *testing.T) {
	t.Parallel()
	got, err := Commitlint{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{{Key: entry, Target: "source", Value: wire.Value(`["never"]`)}}})
	if err != nil || len(got.Files) != 1 || got.Files[0].Text != "{\n  \"rules\": {\n    \"body-empty\": [2, \"never\"]\n  }\n}\n" {
		t.Errorf("%+v, %v", got, err)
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
