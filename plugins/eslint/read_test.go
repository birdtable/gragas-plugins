package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// anyConfig is a config that names no folder and no rule, for a test whose prints are what it reads.
const anyConfig = `[{"data":{"text":"export default [];\n"},"path":"eslint.config.mjs"}]`

// readEntries is the entries of a case's request, each key to "off" or its severity.
func readEntries(t *testing.T, name string) map[string]string {
	t.Helper()
	var resp struct {
		Ok struct {
			Entries []struct {
				Key, Severity string
				On            bool
			}
		}
	}
	out := answer(t, caseRequest(t, name))
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Ok.Entries {
		if _, twice := got[e.Key]; twice {
			t.Fatalf("%s is read twice: %s", e.Key, out)
		}
		got[e.Key] = e.Severity
		if !e.On {
			got[e.Key] = "off"
		}
	}
	return got
}

// TestTheConfigReadFindsTheTypedRules: the preset of a typed rule, a core rule and the setting, read back from the
// tool's own prints for a JavaScript and a TypeScript file, gives each entry on at the severity written, and a plain rule the config holds for JavaScript files alone.
func TestTheConfigReadFindsTheTypedRules(t *testing.T) {
	got := readEntries(t, "23-entries")
	for _, key := range []string{scopeMark + "typescript-eslint/no-floating-promises", directivesKey, "no-var", "no-debugger"} {
		if got[key] != "error" {
			t.Errorf("%s reads as %q, want error: %v", key, got[key], got)
		}
	}
}

// TestAConfigWithNoTypeScriptPatternReads: ESLint prints "undefined" for a TypeScript file no config object names.
func TestAConfigWithNoTypeScriptPatternReads(t *testing.T) {
	if got := readEntries(t, "24-entries"); got["no-var"] != "error" {
		t.Errorf("no-var reads as %q, want error: %v", got["no-var"], got)
	}
}

// TestARuleLowerForOneFileIsNotHidden: of a rule both prints hold, the read gives the weaker; a typed rule, or one of TypeScript alone, is read from
// the TypeScript print alone, since a config turns it off for JavaScript files.
func TestARuleLowerForOneFileIsNotHidden(t *testing.T) {
	typed := scopeMark + "typescript-eslint/no-floating-promises"
	alone := scopeMark + "typescript-eslint/no-require-imports"
	printed := func(rules string) string {
		b, err := json.Marshal(`{"rules":{` + rules + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		return `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
	}
	js := printed(`"a":[2],"b":[0],"only-js":[2],"` + typed + `":[0],"` + alone + `":[0]`)
	ts := printed(`"a":[1],"b":[2],"only-ts":[2],"` + typed + `":[2],"` + alone + `":[2]`)
	out := answer(t, []byte(`{"body":{"config":`+anyConfig+`,"have":[`+js+`,`+ts+`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"entries"}`))
	var resp struct {
		Ok struct {
			Entries []struct {
				Key, Severity string
				On            bool
			}
		}
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Ok.Entries {
		got[e.Key] = e.Severity
		if !e.On {
			got[e.Key] = "off"
		}
	}
	for key, want := range map[string]string{"a": "warning", "b": "off", "only-js": "error", "only-ts": "error", typed: "error", alone: "error"} {
		if got[key] != want {
			t.Errorf("%s reads as %q, want %q: %s", key, got[key], want, out)
		}
	}
}

// TestTheConfigReadPrintsATypeScriptFileToo: the config read prints the config of a JavaScript file and of a TypeScript
// one, since ESLint prints only what applies to the file named.
func TestTheConfigReadPrintsATypeScriptFileToo(t *testing.T) {
	out := string(answer(t, caseRequest(t, "1-plan")))
	for _, probe := range []string{"{scratch}/probe.js", "{scratch}/probe.ts"} {
		if !strings.Contains(out, probe) {
			t.Errorf("no step prints the config of %s: %s", probe, out)
		}
	}
}

// TestTheReadReportsESLintReactsSettings: a project's settings["react-x"] change what @eslint-react's rules find, so
// each of its rules that is on carries them in its options, where the preset's rule has none. A setting that holds for
// TypeScript files alone is not hidden by the JavaScript print.
func TestTheReadReportsESLintReactsSettings(t *testing.T) {
	printed := func(text string) string {
		b, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
	}
	const rules = `"rules":{"@eslint-react/no-missing-key":[2],"@eslint-react/no-array-index-key":[0],"no-var":[2]}`
	read := func(js, ts string) string {
		return string(answer(t, []byte(`{"body":{"config":`+anyConfig+`,"have":[`+printed(js)+`,`+printed(ts)+`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"entries"}`)))
	}
	plain := `{` + rules + `}`
	set := `{"settings":{"react-x":{"importSource":"@pika/react"}},` + rules + `}`
	const carried = `"options":{"settings.react-x":{"importSource":"@pika/react"}}`
	// a setting one kind of file alone has is also a difference between the two, which the read names beside it where
	// the config is not bare
	const oneKind = `"options":{"scope.notJudgedFor":["**/*.ts"],"settings.react-x":{"importSource":"@pika/react"}}`
	for name, c := range map[string]struct{ out, want string }{
		"both":             {read(set, set), carried},
		"TypeScript alone": {read(plain, set), oneKind},
		"JavaScript alone": {read(set, plain), oneKind},
	} {
		if strings.Count(c.out, `"settings.react-x"`) != 1 || !strings.Contains(c.out, `"@eslint-react/no-missing-key","on":true,"severity":"error",`+c.want) {
			t.Errorf("%s: the setting is not on the one @eslint-react rule that is on: %s", name, c.out)
		}
	}
	if out := read(plain, plain); strings.Contains(out, "react-x") {
		t.Errorf("no setting, yet: %s", out)
	}
}

// TestTheReadTellsAReactVersion: a version that is a plain x.y.z is no difference from the preset, but below 19.0.0 it
// stays one on the rules that then look at nothing or at less. Every other value and every other setting stays one.
func TestTheReadTellsAReactVersion(t *testing.T) {
	read := func(set string) string {
		out := `{"settings":{"react-x":` + set + `},"rules":{"@eslint-react/no-missing-key":[2],"@eslint-react/no-context-provider":[2],` +
			`"@eslint-react/no-forward-ref":[2],"@eslint-react/no-use-context":[2],"@eslint-react/no-unstable-context-value":[2]}}`
		b, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		run := `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
		return string(answer(t, []byte(`{"body":{"config":`+anyConfig+`,"have":[`+run+`,`+run+`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"entries"}`)))
	}
	for _, tc := range []struct {
		set     string
		carried int
	}{
		{`{"version":"19.0.0"}`, 0},
		{`{"version":"19.2.1"}`, 0},
		{`{"version":"20.0.0"}`, 0},
		{`{"version":"18.3.1"}`, 4},
		{`{"version":"9.0.0"}`, 4},
		{`{"version":"19.0.0-rc.1"}`, 5},
		{`{"version":"19"}`, 5},
		{`{"version":"^19.0.0"}`, 5},
		{`{"version":""}`, 5},
		{`{"version":19}`, 5},
		{`{"version":"latest"}`, 5},
		{`{"version":"detect"}`, 5},
		{`{"version":"19.0.0","importSource":"@pika/react"}`, 5},
	} {
		out := read(tc.set)
		if n := strings.Count(out, `"settings.react-x"`); n != tc.carried {
			t.Errorf("%s: %d rules carry the setting, want %d: %s", tc.set, n, tc.carried, out)
		}
		if tc.carried == 4 && strings.Contains(out, `"@eslint-react/no-missing-key","on":true,"severity":"error","options"`) {
			t.Errorf("%s: no-missing-key does not read the version: %s", tc.set, out)
		}
		if strings.Contains(tc.set, "importSource") && strings.Contains(out, `"version"`) {
			t.Errorf("%s: a plain version is told beside another setting: %s", tc.set, out)
		}
	}
}

// TestTheVersionRulesAreReadForThePinnedPlugin: which rules read React's version was read in one release of the
// plugin, so a move of the pin asks for the list to be read again.
func TestTheVersionRulesAreReadForThePinnedPlugin(t *testing.T) {
	want := "@eslint-react/eslint-plugin@" + versionRulesReadAt
	if !bytes.Contains(adapter, []byte(`"`+want+`"`)) {
		t.Fatalf("the adapter does not pin %s: read which rules look at React's version in the pinned release, then move versionRulesReadAt", want)
	}
}

// TestPrintRoundsMayRunSideBySide: a print looks at the config and at the empty probe of its own and collects nothing,
// so a round of them is marked independent. One probe placed above another, or twice, takes the mark away.
func TestPrintRoundsMayRunSideBySide(t *testing.T) {
	out := answer(t, []byte(`{"body":{"config":`+anyConfig+`,"fixtures":[],"for":"config","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"plan"}`))
	if !strings.Contains(string(out), `"independent":true`) {
		t.Errorf("a print round is not marked independent: %s", out)
	}
	step := func(paths ...string) wire.Step {
		run := &wire.Run{}
		for _, p := range paths {
			run.Place = append(run.Place, wire.File{Path: p})
		}
		return wire.Step{Run: run}
	}
	for name, c := range map[string]struct {
		steps []wire.Step
		want  bool
	}{
		"two probes":     {[]wire.Step{step("probe.js"), step("a/probe.js")}, true},
		"one twice":      {[]wire.Step{step("probe.js"), step("probe.js")}, false},
		"one above":      {[]wire.Step{step("a"), step("a-b"), step("a/probe.js")}, false},
		"one below, too": {[]wire.Step{step("a/probe.js"), step("a")}, false},
		"two cases":      {[]wire.Step{step("legacy/probe.js"), step("Legacy/probe.js")}, false},
		"above, cased":   {[]wire.Step{step("probe.js"), step("PROBE.JS/probe.js")}, false},
		"dots at an end": {[]wire.Step{step("a/probe.js"), step("a./probe.js")}, false},
	} {
		if got := apartSteps(c.steps); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

// TestTheBuiltFileIsReadInARoundOfItsOwn: the prints of a config that takes the built file are in rounds that hold
// nothing else, so they run side by side. Where its own prints need more than one round, the first round prints too,
// and a whole round more is left for the folders the built file alone names.
func TestTheBuiltFileIsReadInARoundOfItsOwn(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		folders, named int
		want           []string
	}{
		"a new project":   {0, 0, []string{"1 steps", "2 side by side"}},
		"16 own prints":   {7, 0, []string{"1 steps", "16 side by side"}},
		"18 own prints":   {8, 0, []string{"16 steps", "3 side by side"}},
		"18, and 20 more": {8, 20, []string{"16 steps", "16 side by side", "15 side by side"}},
	} {
		own, built := "", "export default [\n"
		for n := range c.folders {
			own += fmt.Sprintf(`, { files: ["d%d/**"] }`, n)
		}
		for n := range c.named {
			built += fmt.Sprintf("  { \"files\": [\"b%d/**\"] },\n", n)
		}
		built += "];\n"
		config := []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte("import preset from \"" + builtTarget + "\";\n\nexport default [...preset" + own + "];\n")}}}
		var have []wire.Result
		var got []string
		for round := range rounds {
			plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
			if err != nil {
				t.Fatal(err)
			}
			how := "steps"
			if plan.Independent {
				how = "side by side"
			}
			got = append(got, fmt.Sprintf("%d %s", len(plan.Steps), how))
			for _, s := range plan.Steps {
				if s.Read != nil {
					have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}})
					continue
				}
				have = append(have, wire.Result{Kind: wire.KindRun})
			}
			if plan.Final {
				break
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
