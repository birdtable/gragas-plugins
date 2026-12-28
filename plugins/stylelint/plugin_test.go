package main

import (
	"path"
	"reflect"
	"slices"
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
		"2-plan":      {`"--print-config","{scratch}/gragas-probe.css","--config","{scratch}/.stylelintrc.json"`},
		"5-plan":      {`"--config","{scratch}/gragas-printed.json","--output-file","{scratch}/gragas-report.json","{scratch}/a.css"`, `"collect":["gragas-report.json"]`},
		"6-plan":      {`"steps":[]`},
		"26-findings": {`"ran":false`, `printed whole, at rules.color-no-hex.1.message`},
		"3-plan":      {`no config to run with`},
		"11-entries":  {`"key":"declaration-property-value-allowed-list:stacking","on":true,"severity":"warning","value":{"z-index":["1"]},"except":[]}`, `"key":"declaration-property-value-disallowed-list:named-color","on":true,"severity":"error","value":{"/color$/":["red"]},"except":[]}`, `"key":"declaration-property-value-disallowed-list:negative"`, `"key":"reportDescriptionlessDisables","on":true,"severity":"error","except":[]}`},
		"24-findings": {`"key":"declaration-property-value-disallowed-list:negative"`, `"key":"declaration-property-value-disallowed-list:named-color"`, `"key":"reportDescriptionlessDisables"`},
		"13-entries":  {`"key":"block-no-empty","on":false`, `"key":"color-no-hex","on":true,"severity":"error","value":true`, `"severity":"warning","value":{"outline":["none"]},"options":{"message":"m"}`},
		"12-entries":  {`did not print the config: exit 78: bad config`},
		"21-findings": {`"ran":true`, `"key":"color-no-hex"`, `"path":"a.css"`, `"line":2`},
		"22-findings": {`"ran":true,"findings":[]`},
		"23-findings": {`"ran":false`, `bad config`},
		"32-build":    {`with two values`, `"path":"/packages/0/entries/1/value"`},
		"31-build":    {`[r.1/named-color: /color$/; r.1/negative: margin]`, `\"block-no-empty\": null`, `\"severity\": \"warning\"`, `export default`, `"target":"./.gragas/presets/stylelint/stylelint.config.mjs"`},
		"33-build":    {`__proto__`},
		"9-build":     {`"path":"apps/web/stylelint.config.mjs"`, `"target":"../../.gragas/presets/stylelint/apps/web/stylelint.config.mjs"`, `"path":"stylelint.shown.json"`, `legacy/**`, `theme/**`, `theme/old/**`},
		"8-plan":      {`"kind":"read","glob":".gragas/presets/stylelint/stylelint.config.mjs"`},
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
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".stylelintrc.json", rc), ran(0, `{"rules":{}}`, "", ""), ran(0, "", report, "")), Fixtures: []string{sheet}})
		if err != nil || got.Ran {
			t.Errorf("%s: ran %v, %v", name, got.Ran, err)
		}
	}
}

// TestRefusals holds the entries and the build requests that are refused.
func TestRefusals(t *testing.T) {
	for name, printed := range map[string]string{"an unknown rule": `{"rules":{"x":[]}}`, "an unknown severity": `{"rules":{"x":[true,{"severity":"info"}]}}`} {
		if _, err := (Stylelint{}).Entries(wire.EntriesRequest{Gathered: gathered(conf(".stylelintrc.json", rc), ran(0, printed, "", "")), Target: "source"}); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	for name, e := range map[string]wire.PresetEntry{
		"a plugin's rule":                  {Key: "scss/x", Target: "source"},
		"info":                             {Key: "a", Target: "source", Severity: wire.SeverityInfo},
		"a null value":                     {Key: "a", Target: "source", Value: wire.Value("null")},
		"a list":                           {Key: "a", Target: "source", Options: wire.Value("[1]")},
		"a name on a rule that takes none": {Key: "color-no-hex:x", Target: "source", Rules: []string{"r.1"}},
		"a part of no rule":                {Key: disallowed + ":a", Target: "source", Value: wire.Value(`{"margin":["x"]}`)},
		"a part with options":              {Key: disallowed + ":a", Target: "source", Rules: []string{"r.1"}, Value: wire.Value(`{"margin":["x"]}`), Options: wire.Value(`{"message":"m"}`)},
		"a part that is no object":         {Key: disallowed + ":a", Target: "source", Rules: []string{"r.1"}, Value: wire.Value(`["x"]`)},
		"a part with no name":              {Key: disallowed + ":", Target: "source", Rules: []string{"r.1"}, Value: wire.Value(`{"margin":["x"]}`)},
		"a directive entry with a value":   {Key: directives, Target: "source", Value: wire.Value("true")},
	} {
		if _, err := build(e); err == nil {
			t.Errorf("%s is written", name)
		}
	}
}

// build is the build of one package with these entries.
func build(entries ...wire.PresetEntry) (wire.BuildResponse, error) {
	pkg := wire.BuildPackage{}
	for _, e := range entries {
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: e})
	}
	return Stylelint{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{pkg}})
}

const disallowed = "declaration-property-value-disallowed-list"

// TestParts holds how the named parts of one setting become it, and which of them are refused together.
func TestParts(t *testing.T) {
	part := func(name, value string, severity wire.Severity) wire.PresetEntry {
		return wire.PresetEntry{Key: disallowed + ":" + name, Target: "source", Severity: severity, Rules: []string{"r." + name}, Value: wire.Value(value)}
	}
	off := part("gone", `{"top":["0"]}`, "")
	off.Off = true
	trial := part("new", `{"left":["0"]}`, "")
	trial.Trial = true
	got, err := build(part("a", `{"margin":["x"]}`, ""), part("b", `{"margin":["x"],"color":"red"}`, ""), off, trial)
	if err != nil {
		t.Fatal(err)
	}
	text := got.Files[0].Text
	for _, want := range []string{`[r.a/a: margin; r.b/b: color, margin]`, `"severity": "error"`} {
		if !strings.Contains(text, want) {
			t.Errorf("no %s in %s", want, text)
		}
	}
	if strings.Contains(text, "top") || strings.Contains(text, "left") || len(got.NotDone) != 1 {
		t.Errorf("a part that is off or on trial is written, or the trial one is not said: %v\n%s", got.NotDone, text)
	}
	if got, err = build(trial); err != nil || !strings.Contains(got.Files[0].Text, `"severity": "warning"`) {
		t.Errorf("a part on trial alone: %v, %v", got.Files, err)
	}
	if got, err = build(off); err != nil || !strings.Contains(got.Files[0].Text, `"`+disallowed+`": null`) {
		t.Errorf("a part that is off alone: %v, %v", got.Files, err)
	}

	whole := wire.PresetEntry{Key: disallowed, Target: "source", Value: wire.Value(`{"top":["0"]}`)}
	for want, entries := range map[string][]wire.PresetEntry{
		`state "margin" with two values`: {part("a", `{"margin":["x"]}`, ""), part("b", `{"margin":["y"]}`, "")},
		"state two severities":           {part("a", `{"margin":["x"]}`, ""), part("b", `{"color":["y"]}`, wire.SeverityWarning)},
		"cannot be both":                 {part("a", `{"margin":["x"]}`, ""), whole},
		"is set twice":                   {part("a", `{"margin":["x"]}`, ""), part("a", `{"color":["y"]}`, "")},
	} {
		if _, err := build(entries...); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
}

// TestShared holds what a read and a report answer where the mark does not cover everything.
func TestShared(t *testing.T) {
	value := `{"margin":["x"],"top":["0"]}`
	printed := `{"rules":{"` + disallowed + `":[` + value + `,{"message":"Disallowed \"%s: %s\" [r.1/a: margin]","severity":"error"}]}}`
	got, err := Stylelint{}.Entries(wire.EntriesRequest{Gathered: gathered(conf(".stylelintrc.json", rc), ran(0, printed, "", "")), Target: "source"})
	if err != nil || len(got.Entries) != 2 || got.Entries[0].Key != disallowed+":a" || got.Entries[1].Key != disallowed || string(got.Entries[1].Value) != `{"top":["0"]}` {
		t.Errorf("a property no name lists stays under the rule: %+v, %v", got.Entries, err)
	}
	for text, want := range map[string]string{
		`Disallowed "margin: x" [r.1/a: margin] (x-list)`:  disallowed + ":a",
		`Disallowed "top: 0" [r.1/a: margin] (x-list)`:     disallowed,
		`Disallowed value "0" for property "top" (x-list)`: disallowed,
	} {
		if k := keys(disallowed, text); len(k) != 1 || k[0] != want {
			t.Errorf("%s belongs to %v, want %s", text, k, want)
		}
	}
}

// TestHidden: a key that hides a finding or changes what a rule reads, and stands in no entry, is refused by name.
func TestHidden(t *testing.T) {
	read := func(file, text, printed string) error {
		_, err := Stylelint{}.Entries(wire.EntriesRequest{Gathered: gathered(conf(file, text), ran(0, printed, "", "")), Target: "source"})
		return err
	}
	const jsonFile = ".stylelintrc.json"
	const plain = `{"rules":{"color-no-hex":[true]}}`
	for want, printed := range map[string]string{
		"quiet":                `{"quiet":true,"rules":{}}`,
		"fix":                  `{"fix":true,"rules":{}}`,
		"configurationComment": `{"configurationComment":"x","rules":{}}`,
		"languageOptions":      `{"languageOptions":{"syntax":{}},"rules":{}}`,
		"referenceFiles":       `{"referenceFiles":["a.css"],"rules":{}}`,
		"bogus":                `{"bogus":1,"rules":{}}`,
	} {
		if err := read(jsonFile, rc, printed); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	harmless := `{"$schema":"s","quiet":false,"fix":false,"customSyntax":"postcss-scss","reportNeedlessDisables":true,` +
		`"reportInvalidScopeDisables":true,"reportUnscopedDisables":true,"ignoreDisables":true,"allowEmptyInput":true,` +
		`"ignoreFiles":["x"],"maxWarnings":0,"formatter":"json","validate":true,"_pluginFunctions":{},"rules":{}}`
	if err := read(jsonFile, rc, harmless); err != nil {
		t.Errorf("keys that hide nothing: %v", err)
	}
	for name, c := range map[string]struct{ file, text, want string }{
		"a rule set":            {jsonFile, `{"overrides":[{"files":["*.scss"],"rules":{"color-no-hex":null}}]}`, "color-no-hex"},
		"a rule set, in YAML":   {".stylelintrc.yaml", "overrides:\n  - files: ['*.scss']\n    rules:\n      color-no-hex: true\n", "color-no-hex"},
		"a rule set, no ext":    {".stylelintrc", "overrides:\n  - files: a\n    rules: {block-no-empty: null}\n", "block-no-empty"},
		"an extends":            {jsonFile, `{"overrides":[{"files":["*.scss"],"extends":"stylelint-config-x"}]}`, "extends"},
		"another key":           {jsonFile, `{"overrides":[{"files":["*.scss"],"quiet":true}]}`, "quiet"},
		"no list":               {jsonFile, `{"overrides":{"rules":{}}}`, "overrides"},
		"rules in JavaScript":   {"stylelint.config.mjs", `export default {overrides:[{files:["a"],rules:{}}]}`, "overrides"},
		"rules before them":     {"stylelint.config.cjs", `const o = [{rules: {}}]; module.exports = {rules: {}, overrides: o}`, "overrides"},
		"rules by a name":       {"stylelint.config.mjs", `const rules = {"color-no-hex": null}; const scss = {files: ["*.scss"], rules}; export default {rules: {}, overrides: [scss]}`, "overrides"},
		"extends by a name":     {"stylelint.config.mjs", `const scss = {files: ["*.scss"], extends: "stylelint-config-x"}; export default {rules: {}, overrides: [scss]}`, "overrides"},
		"an imported override":  {"stylelint.config.mjs", `import scss from "some-package"; export default {rules: {}, overrides: [scss]}`, "overrides"},
		"quiet in JavaScript":   {"stylelint.config.mjs", `export default {rules: {}, overrides: [{files: ["*.scss"], quiet: true}]}`, "overrides"},
		"a list added to":       {"stylelint.config.mjs", `export default {overrides: [{files: ["a"]}].concat(more)}`, "overrides"},
		"a list changed later":  {"stylelint.config.mjs", `const c = {overrides: [{files: ["a"]}]}; c.overrides[0].quiet = true; export default c`, "overrides"},
		"another case of a key": {jsonFile, `{"overrides":[{"files":["*.scss"],"rules":{"color-no-hex":null}}],"Overrides":[]}`, "color-no-hex"},
		"a quoted key":          {"stylelint.config.mjs", `export default {"overrides": [{files: ["a"], quiet: true}]}`, "overrides"},
		"a computed key":        {"stylelint.config.mjs", `export default {["overrides"]: [{files: ["a"], quiet: true}]}`, "overrides"},
		"after a spread":        {"stylelint.config.mjs", `export default {...base.overrides}`, "overrides"},
		"beside the rule name":  {"stylelint.config.mjs", `export default {rules: {"declaration-block-no-shorthand-property-overrides": true}, overrides: o}`, "overrides"},
		"a name half quoted":    {"stylelint.config.mjs", `export default {rules: {}, x: a-overrides}`, "overrides"},
		"two kinds of quote":    {"stylelint.config.mjs", `export default {rules: {"a-overrides': true}}`, "overrides"},
	} {
		if err := read(c.file, c.text, plain); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %s, got %v", name, c.want, err)
		}
	}
	for file, text := range map[string]string{
		jsonFile:               `{"rules":{},"overrides":[{"name":"vue","files":["*.vue"],"customSyntax":"postcss-html"}]}`,
		".stylelintrc.yml":     "overrides:\n  - files: ['*.scss']\n    customSyntax: postcss-scss\n",
		"stylelint.config.mjs": `export default {rules: {}, overrides: [{files: ["*.vue"], customSyntax: "postcss-html"}]}`,
		"stylelint.config.cjs": "module.exports = {\n  overrides: [\n    // Vue\n    {name: 'vue', 'files': ['*.vue', `*.svelte`], customSyntax: \"postcss-html\",}, /* and */\n    {files: \"*.scss\", customSyntax: 'postcss-scss'},\n  ],\n};\n",
	} {
		if err := read(file, text, plain); err != nil {
			t.Errorf("an override that only gives a syntax, %s: %v", file, err)
		}
	}
	// A rule's own name ends in the word. Quoted whole, it is not the key: in single quotes, and in the file the
	// plugin writes with that rule set.
	built, err := build(wire.PresetEntry{Key: "declaration-block-no-shorthand-property-overrides", Target: "source", Severity: wire.SeverityError, Value: wire.Value("true"), Rules: []string{"r.1"}})
	if err != nil || len(built.Files) != 1 || !strings.Contains(built.Files[0].Text, `"declaration-block-no-shorthand-property-overrides"`) {
		t.Fatalf("no built file with the rule: %v %+v", err, built)
	}
	for name, text := range map[string]string{
		"single quotes": `export default {rules: {'declaration-block-no-shorthand-property-overrides': true}}`,
		"the built one": built.Files[0].Text,
	} {
		if err := read("stylelint.config.mjs", text, plain); err != nil {
			t.Errorf("a rule named in %s: %v", name, err)
		}
	}
}

// TestRunHoldsThePrintedConfig: a run prints the config first, and ends as not run where that config hides findings
// (`fix` repairs the scratch copy, so the repaired problem is not reported) or was not printed.
func TestRunHoldsThePrintedConfig(t *testing.T) {
	run := func(have ...wire.Result) wire.FindingsResponse {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".stylelintrc.json", rc), have...), Fixtures: []string{sheet}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	lint := ran(0, "", control, "")
	for name, first := range map[string]wire.Result{
		"fix":               ran(0, `{"fix":true,"rules":{}}`, "", ""),
		"quiet":             ran(0, `{"quiet":true,"rules":{}}`, "", ""),
		"no printed config": ran(0, "", "", ""),
		"a failed print":    ran(78, `{"rules":{}}`, "", "bad config"),
	} {
		if got := run(first, lint); got.Ran {
			t.Errorf("%s: the run reads as checked", name)
		}
	}
	if got := run(lint); got.Ran {
		t.Error("a run with no print before it reads as checked")
	}
	if got := run(ran(0, `{"fix":false,"quiet":false,"rules":{}}`, "", ""), lint); !got.Ran {
		t.Errorf("fix and quiet false: %s", got.Why)
	}
}

// TestPrintedOverrides: a JSON or YAML config whose override gives a syntax or a plugin, which the print of one file
// does not hold, ends the run as not run; and a JavaScript config is printed through the wrapper.
func TestPrintedOverrides(t *testing.T) {
	print := ran(0, `{"rules":{}}`, "", "")
	for _, key := range []string{"customSyntax", "plugins"} {
		config := conf(".stylelintrc.json", `{"rules":{},"overrides":[{"files":["*.scss"],"`+key+`":"x"}]}`)
		if why := unchecked(&print, config, "/scratch"); !strings.Contains(why, "overrides.0."+key) {
			t.Errorf("%s: %q", key, why)
		}
	}
	if why := unchecked(&print, conf(".stylelintrc.json", rc), "/scratch"); why != "" {
		t.Errorf("a plain config: %q", why)
	}
	step := printing("stylelint.config.mjs")
	if got := step.Argv[len(step.Argv)-1]; got != "{scratch}/"+wrapperName || len(step.Place) != 2 {
		t.Fatalf("a JavaScript config is not printed through the wrapper: %v", step.Argv)
	}
	if text := string(step.Place[1].Data.Data); !strings.Contains(text, `from "./stylelint.config.mjs"`) || !strings.Contains(text, unprintable+": found") {
		t.Errorf("the wrapper: %s", text)
	}
}

// TestValueOverLines:a value of two lines still belongs to its named entry.
func TestValueOverLines(t *testing.T) {
	text := "Disallowed \"margin: a\n    b\" [r.1/a: margin] (x-list)"
	if k := keys(disallowed, text); len(k) != 1 || k[0] != disallowed+":a" {
		t.Errorf("belongs to %v", k)
	}
}

// TestWritesAndOddRules: a config that makes a run write a cache file, and an override whose rules are no plain
// mapping, are both refused.
func TestWritesAndOddRules(t *testing.T) {
	if err := hiding([]byte(`{"cache":true,"rules":{}}`), "/c"); err == nil || !strings.Contains(err.Error(), "cache") {
		t.Errorf("cache true: %v", err)
	}
	if err := hiding([]byte(`{"cache":false,"cacheLocation":"x","rules":{}}`), "/c"); err != nil {
		t.Errorf("cache false: %v", err)
	}
	odd := "overrides:\n  - files: a\n    rules:\n      color-no-hex: null\n      1: null\n"
	if err := overridden(".stylelintrc.yaml", odd, "/c"); err == nil {
		t.Error("rules with a key that is no string pass")
	}
}

// TestBuiltBelowIsReadBack: a config read plans and reads every file build writes at the path build gives it, a
// package's below the root too, which is how the built files are read back. Any other config below the root stays
// refused, and a run takes none.
func TestBuiltBelowIsReadBack(t *testing.T) {
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "color-no-hex", Target: "source", Rules: []string{"r.1"}}}
	req := wire.BuildRequest{}
	for _, folder := range []string{"", "apps/web", "apps/api"} {
		req.Packages = append(req.Packages, wire.BuildPackage{Folder: folder, Entries: []wire.BuildEntry{entry}})
	}
	built, err := Stylelint{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	plan := func(config []wire.Config, use wire.For) (wire.PlanResponse, error) {
		return Stylelint{}.Plan(wire.PlanRequest{Gathered: gathered(config), For: use, Target: "source", Fixtures: []string{sheet}})
	}
	entries := func(config []wire.Config) (wire.EntriesResponse, error) {
		return Stylelint{}.Entries(wire.EntriesRequest{Gathered: gathered(config, ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")), Target: "source"})
	}
	read := []string{}
	for _, f := range built.Files {
		if f.Role != wire.RoleBuilt {
			continue
		}
		read = append(read, f.Path)
		got, err := plan(conf(f.Path, f.Text), wire.ForConfig)
		probe := path.Join(path.Dir(f.Path), probeName)
		argv := []string{"--print-config", "{scratch}/" + probe, "--config", "{scratch}/" + f.Path}
		if err != nil || len(got.Steps) != 1 || !slices.Equal(got.Steps[0].Run.Argv, argv) || got.Steps[0].Run.Place[0].Path != probe {
			t.Errorf("%s: the config read is %+v, %v", f.Path, got.Steps, err)
		}
		if got, err := entries(conf(f.Path, f.Text)); err != nil || len(got.Entries) != 1 {
			t.Errorf("%s: entries %+v, %v", f.Path, got.Entries, err)
		}
	}
	slices.Sort(read)
	if want := []string{"apps/api/stylelint.config.mjs", "apps/web/stylelint.config.mjs", "stylelint.config.mjs"}; !slices.Equal(read, want) {
		t.Errorf("build writes %q, want %q", read, want)
	}
	other := conf("apps/web/.stylelintrc.json", rc)
	if _, err := entries(other); err == nil {
		t.Error("entries takes a project's own config below the root")
	}
	if _, err := plan(other, wire.ForConfig); err == nil {
		t.Error("a config read takes a project's own config below the root")
	}
	if _, err := plan(conf("apps/web/stylelint.config.mjs", "export default {}"), wire.ForRun); err == nil {
		t.Error("a run takes a config below the root")
	}
}

// TestBuiltOverridesAreRead: entries reads a built file with overrides, at the root and in a package folder. What holds
// in every file is the entry, and each override is an exception of the entries it sets, in the file's order.
func TestBuiltOverridesAreRead(t *testing.T) {
	entry := func(key, value string, files, exempt []string) wire.BuildEntry {
		e := wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{"r.1"}}
		return wire.BuildEntry{PresetEntry: e, Files: files, Exempt: exempt}
	}
	pkg := func(folder string) []wire.BuildEntry {
		return []wire.BuildEntry{
			entry("block-no-empty", "true", []string{}, []string{}),
			entry("color-no-hex", "true", []string{"**/*.scss"}, []string{folder + "legacy/**"}),
			entry(disallowed+":a", `{"margin":["x"]}`, []string{}, []string{}),
			entry(disallowed+":b", `{"top":["0"]}`, []string{"**/*.scss"}, []string{}),
		}
	}
	built, err := Stylelint{}.Build(wire.BuildRequest{Mark: "Generated by gragas from the rulebook.", Packages: []wire.BuildPackage{{Folder: "", Entries: pkg("")}, {Folder: "apps/web", Entries: pkg("apps/web/")}}})
	if err != nil {
		t.Fatal(err)
	}
	on, off := true, false
	read := 0
	for _, f := range built.Files {
		if f.Role != wire.RoleBuilt {
			continue
		}
		read++
		// the print of the .css probe holds what is outside overrides
		got, err := Stylelint{}.Entries(wire.EntriesRequest{Gathered: gathered(conf(f.Path, f.Text), ran(0, `{"rules":{}}`, "", "")), Target: "source"})
		if err != nil {
			t.Errorf("%s: %v", f.Path, err)
			continue
		}
		byKey := map[string]wire.Entry{}
		keys := []string{}
		for _, e := range got.Entries {
			byKey[e.Key] = e
			keys = append(keys, e.Key)
			if e.Except == nil {
				t.Errorf("%s: %s says no exceptions, not even none", f.Path, e.Key)
			}
		}
		if want := []string{"block-no-empty", "color-no-hex", disallowed + ":a", disallowed + ":b"}; !slices.Equal(keys, want) {
			t.Errorf("%s: read %q, want %q", f.Path, keys, want)
		}
		if e := byKey["block-no-empty"]; !e.On || len(e.Except) != 0 {
			t.Errorf("%s: a rule of every file is %+v", f.Path, e)
		}
		want := []wire.Except{
			{Files: []string{"**/*.scss"}, On: &on, Severity: wire.SeverityError, Value: wire.Value("true")},
			{Files: []string{"legacy/**"}, On: &off},
		}
		if e := byKey["color-no-hex"]; e.On || !reflect.DeepEqual(e.Except, want) {
			t.Errorf("%s: a rule of some files is %+v", f.Path, e)
		}
		if e := byKey[disallowed+":a"]; !e.On || len(e.Except) != 1 || !*e.Except[0].On {
			t.Errorf("%s: a part of every file, held by the override of some, is %+v", f.Path, e)
		}
		if e := byKey[disallowed+":b"]; e.On || len(e.Except) != 1 || !*e.Except[0].On || string(e.Except[0].Value) != `{"top":["0"]}` {
			t.Errorf("%s: a part of some files is %+v", f.Path, e)
		}
	}
	if read != 2 {
		t.Errorf("%d built files, want the root's and apps/web's", read)
	}
	own := `export default {rules: {}, overrides: [{files: ["a"], rules: {}}]}`
	if _, err := (Stylelint{}).Entries(wire.EntriesRequest{Gathered: gathered(conf("stylelint.config.mjs", own), ran(0, `{"rules":{}}`, "", "")), Target: "source"}); err == nil {
		t.Error("a project's own overrides of rules are read")
	}
}
