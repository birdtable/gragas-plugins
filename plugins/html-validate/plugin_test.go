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

// TestAnswers holds the answer of each case by what it must say.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"--config","{scratch}/.htmlvalidate.json","--print-config","{scratch}/gragas-probe.html"`, `"level":"isolated"`},
		"2-plan":      {`"--formatter","json","{scratch}/a.html"`},
		"3-plan":      {`"argv":["--formatter","json","{scratch}/a.html"]`},
		"11-entries":  {`"key":"no-inline-style","on":true,"severity":"error"`, `"severity":"warning","options":{"relaxed":true}`, `"key":"void-style","on":false`},
		"12-entries":  {`did not print the config: exit 1: bad config`},
		"21-findings": {`"ran":true`, `"key":"no-inline-style"`, `"path":"a.html"`},
		"22-findings": {`"ran":true,"findings":[]`},
		"23-findings": {`"ran":false`, `bad config`},
		"31-preset":   {`\"void-style\": \"off\"`, `\"warn\"`, `export default`},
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
		"a flat config":       conf("html-validate.config.mjs", "export default []"),
		"an import beside it": conf(".htmlvalidate.mjs", `import a from "./a.mjs"; export default a`),
		"a second config":     append(conf(".htmlvalidate.js", rc), conf(".htmlvalidate.json", rc)...),
		"a path outside":      conf("../.htmlvalidate.json", rc),
		"no bytes":            {{Path: ".htmlvalidate.json"}},
	} {
		if _, err := configPath(config); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if got, err := configPath(append(conf("package.json", "{}"), conf(".htmlvalidate.json", rc)...)); err != nil || got != ".htmlvalidate.json" {
		t.Errorf("a package.json beside the config: %q, %v", got, err)
	}
}

// TestNotRun holds the runs that must not read as a clean file.
func TestNotRun(t *testing.T) {
	for name, run := range map[string]wire.Result{
		"no report":            ran(0, "", ""),
		"a null report":        ran(0, "null", ""),
		"a failure, no report": ran(1, "[]", "boom"),
		"another file":         ran(1, `[{"filePath":"/scratch/b.html","messages":[]}]`, ""),
		"another exit":         ran(2, "[]", ""),
	} {
		got, err := HTMLValidate{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), run), Fixtures: []string{page}})
		if err != nil || got.Ran {
			t.Errorf("%s: ran %v, %v", name, got.Ran, err)
		}
	}
}

// TestRefusals holds the entries and the preset requests that are refused.
func TestRefusals(t *testing.T) {
	for name, printed := range map[string]string{"no rules": `{}`, "an unknown severity": `{"rules":{"x":"loud"}}`, "three members": `{"rules":{"x":[2,{},{}]}}`} {
		if _, err := (HTMLValidate{}).Entries(wire.EntriesRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), ran(0, printed, "")), Target: "source"}); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	for name, e := range map[string]wire.PresetEntry{
		"a value": {Key: "a", Target: "source", Value: wire.Value("true")},
		"info":    {Key: "a", Target: "source", Severity: wire.SeverityInfo},
	} {
		if _, err := (HTMLValidate{}).Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}}); err == nil {
			t.Errorf("%s is written", name)
		}
	}
}
