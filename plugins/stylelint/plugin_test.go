package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// answered is the plugin's answer to the case of that name.
func answered(t *testing.T, name string) string {
	t.Helper()
	for _, k := range cases() {
		if k.name == name {
			return strings.TrimSpace(string(answer(t, envelope(t, k))))
		}
	}
	t.Fatalf("no case %s", name)
	return ""
}

// TestAnswers holds the answer of each case by what it must and must not say.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"--print-config","{scratch}/gragas-probe.css"`, `"level":"isolated"`},
		"2-plan":      {`"--output-file","{scratch}/gragas-report.json","{scratch}/a.css"`, `"collect":["gragas-report.json"]`},
		"3-plan":      {`no config to run with`},
		"11-entries":  {`"key":"block-no-empty","on":false`, `"key":"color-no-hex","on":true,"severity":"error","value":true`, `"severity":"warning","value":{"outline":["none"]},"options":{"message":"m"}`},
		"12-entries":  {`did not print the config: exit 78: bad config`},
		"21-findings": {`"ran":true`, `"key":"color-no-hex"`, `"path":"a.css"`, `"line":2`},
		"22-findings": {`"ran":true,"findings":[]`},
		"23-findings": {`"ran":false`, `bad config`},
		"31-preset":   {`\"block-no-empty\": null`, `\"severity\": \"warning\"`, `export default`},
	} {
		got := answered(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s is not in %s", name, w, got)
			}
		}
	}
}

// TestConfigRefused holds the configs the plan does not take.
func TestConfigRefused(t *testing.T) {
	for name, config := range map[string][]wire.Config{
		"a TypeScript config": conf("stylelint.config.ts", "export default {}"),
		"an import beside it": conf("stylelint.config.mjs", `import a from "./a.mjs"; export default a`),
		"a second config":     append(conf(".stylelintrc", rc), conf(".stylelintrc.json", rc)...),
		"a path outside":      conf("../.stylelintrc.json", rc),
		"no bytes":            {{Path: ".stylelintrc.json"}},
	} {
		if _, err := configPath(config); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if got, err := configPath(append(conf("package.json", "{}"), conf(".stylelintrc.json", rc)...)); err != nil || got != ".stylelintrc.json" {
		t.Errorf("a package.json beside the config: %q, %v", got, err)
	}
}

// TestNotRun holds the runs that must not read as a clean file.
func TestNotRun(t *testing.T) {
	for name, report := range map[string]string{
		"a refused option": `[{"source":"/scratch/a.css","invalidOptionWarnings":[{"text":"x"}],"warnings":[]}]`,
		"an ignored file":  `[{"source":"/scratch/a.css","ignored":true,"warnings":[]}]`,
		"a missing file":   `[]`,
		"another file":     `[{"source":"/scratch/b.css","warnings":[]}]`,
		"no JSON":          `boom`,
	} {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".stylelintrc.json", rc), ran(0, "", report, "")), Fixtures: []string{sheet}})
		if err != nil || got.Ran {
			t.Errorf("%s: ran %v, %v", name, got.Ran, err)
		}
	}
}

// TestRefusals holds the entries and the preset requests that are refused.
func TestRefusals(t *testing.T) {
	for name, printed := range map[string]string{"an unknown rule": `{"rules":{"x":[]}}`, "an unknown severity": `{"rules":{"x":[true,{"severity":"info"}]}}`} {
		if _, err := (Stylelint{}).Entries(wire.EntriesRequest{Gathered: gathered(conf(".stylelintrc.json", rc), ran(0, printed, "", "")), Target: "source"}); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	for name, e := range map[string]wire.PresetEntry{
		"a plugin's rule": {Key: "scss/x", Target: "source"},
		"info":            {Key: "a", Target: "source", Severity: wire.SeverityInfo},
		"a null value":    {Key: "a", Target: "source", Value: wire.Value("null")},
		"a list":          {Key: "a", Target: "source", Options: wire.Value("[1]")},
	} {
		if _, err := (Stylelint{}).Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}}); err == nil {
			t.Errorf("%s is written", name)
		}
	}
}
