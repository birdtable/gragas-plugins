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
		"1-plan":      {`"glob":"shared/base.json"`, `"final":false`},
		"2-plan":      {`"rage","--linter"`, `"path":"shared/base.json"`, `"final":true`},
		"3-plan":      {`"--reporter=json","--max-diagnostics=none","{scratch}/a.ts"`, `"level":"isolated"`},
		"4-plan":      {`"path":"biome.json"`},
		"5-plan":      {`was not found`},
		"11-entries":  {`"key":"suspicious/noConsole","on":true,"severity":"warning","options":{"allow":["error"]}`, `"key":"style/noDefaultExport","on":false`, `{"key":"suspicious/noDebugger","on":true}`},
		"12-entries":  {`unknown key`},
		"21-findings": {`"ran":true`, `"key":"suspicious/noConsole"`, `"path":"a.ts"`, `"line":2`, `"severity":"warning"`},
		"22-findings": {`"ran":true,"findings":[]`},
		"23-findings": {`"ran":false`, `configuration resulted in errors`},
		"31-preset":   {`\"preset\": \"none\"`, `\"noDefaultExport\": \"off\"`, `\"level\": \"warn\"`, `gragas.jsonc`},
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
		"a second config": append(conf("biome.json", "{}"), conf("biome.jsonc", "{}")...),
		"a nested config": append(conf("biome.json", "{}"), conf("a/biome.json", "{}")...),
		"no root config":  conf("other.json", "{}"),
		"a path outside":  conf("../biome.json", "{}"),
		"no bytes":        {{Path: "biome.json"}},
		"a package":       conf("biome.json", `{"extends":["@acme/shared"]}`),
		"the root marker": conf("biome.json", `{"extends":"//"}`),
		"above the root":  conf("biome.json", `{"extends":["../x.json"]}`),
		"a GritQL plugin": conf("biome.json", `{"plugins":["./x.grit"]}`),
		"not JSON":        conf("biome.json", `{`),
	} {
		if _, err := gather(gathered(config)); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if _, err := gather(gathered(conf("biome.json", `{"extends":["./a.json"]}`), read("a.json", `{"extends":["./a.json"]}`))); err == nil {
		t.Error("a file that extends itself is taken")
	}
	got, err := gather(gathered(conf("biome.json", `{"extends":["./a.json"]}`), read("a.json", `{"extends":["./b.json"]}`)))
	if err != nil || len(got.missing) != 1 || got.missing[0] != "b.json" {
		t.Errorf("a second level of extends: %v, %v", got, err)
	}
}

// TestGroupLevel holds a level set for a whole group: it is each rule's severity, and replaces what came before.
func TestGroupLevel(t *testing.T) {
	g := gathered(conf("biome.json", `{"extends":["./a.json"],"linter":{"rules":{"suspicious":"warn"}}}`),
		read("a.json", `{"linter":{"rules":{"suspicious":{"noDebugger":"off"}}}}`),
		ran(0, "  Status: Loaded successfully.\n  Enabled rules:\n    suspicious/noDebugger\n", ""))
	got, err := Biome{}.Entries(wire.EntriesRequest{Gathered: g, Target: "source"})
	if err != nil || len(got.Entries) != 1 || !got.Entries[0].On || got.Entries[0].Severity != wire.SeverityWarning {
		t.Errorf("%+v, %v", got, err)
	}
}

// TestNotRun holds the runs that must not read as a clean file.
func TestNotRun(t *testing.T) {
	for name, report := range map[string]string{
		"an ignored file": `{"summary":{"changed":0,"unchanged":0},"diagnostics":[]}`,
		"a cut list":      `{"summary":{"unchanged":1,"diagnosticsNotPrinted":1},"diagnostics":[]}`,
		"another file":    `{"summary":{"unchanged":1},"diagnostics":[{"category":"parse","location":{"path":"b.ts"}}]}`,
		"no summary":      `{}`,
		"no JSON":         `boom`,
	} {
		got, err := Biome{}.Findings(wire.FindingsRequest{Gathered: gathered(conf("biome.json", "{}"), ran(0, report, "")), Fixtures: []string{sheet}})
		if err != nil || got.Ran {
			t.Errorf("%s: ran %v, %v", name, got.Ran, err)
		}
	}
}

// TestRefusals holds the fixtures and the preset entries that are refused.
func TestRefusals(t *testing.T) {
	for _, fixture := range []string{"a.md", "biome.json", "../a.ts"} {
		if _, err := (Biome{}).Plan(wire.PlanRequest{Gathered: gathered(nil), For: wire.ForRun, Target: "source", Fixtures: []string{fixture}}); err == nil {
			t.Errorf("the fixture %s is run", fixture)
		}
	}
	for name, e := range map[string]wire.PresetEntry{
		"a bare name": {Key: "noDebugger", Target: "source"},
		"a value":     {Key: "a/b", Target: "source", Value: wire.Value("3")},
		"the preset":  {Key: "preset/b", Target: "source"},
	} {
		if _, err := (Biome{}).Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}}); err == nil {
			t.Errorf("%s is written", name)
		}
	}
}
