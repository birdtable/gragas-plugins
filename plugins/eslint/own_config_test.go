package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// answered is compare's answer for a config that takes the built file and whose every probe prints rules, each line,
// missing rule and unseen note as one text.
func answered(t *testing.T, packages []packageEntries, config, rules, placedRules string) []string {
	t.Helper()
	built := builtOf(t, "", packages...)
	out, err := buildPlugin(t).Compare(wire.CompareRequest{
		ToolVersion:  "10.16.0",
		Packages:     packages,
		Built:        []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
		Own:          []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
		Results:      planned(t, builtPath, config, built, rules),
		BuiltResults: planned(t, builtRead, built, built, placedRules),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict)+" "+strings.Join(l.Folders, ",")+" "+string(l.Theirs))
	}
	for _, m := range out.Missing {
		got = append(got, m.Rule+" missing")
	}
	for _, u := range out.Unread {
		got = append(got, "unread "+u.Why)
	}
	for _, u := range out.Unseen {
		got = append(got, "unseen "+u.Why)
	}
	return got
}

// rootRule is one package at the root with one rule of no files.
func rootRule() []packageEntries {
	return []packageEntries{{Entries: []packageEntry{ofPackage("no-console", nil, nil, []string{"logs"})}}}
}

const takesPreset = "import preset from \"" + builtTarget + "\";\n\nexport default [...preset, "

// TestNoPrintIsAskedForInNodeModules: ESLint ignores the folder by itself, and under pnpm a print asked for there fails,
// so the whole config would go unjudged.
func TestNoPrintIsAskedForInNodeModules(t *testing.T) {
	config := takesPreset + `{ ignores: ["node_modules/**", "**/node_modules/", "apps/web/node_modules/**"] }];` + "\n"
	of := []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte(config)}}}
	for _, probe := range probed(of) {
		if strings.Contains("/"+probe, "/node_modules/") {
			t.Errorf("a print is asked for in %s", probe)
		}
	}
	got := answered(t, rootRule(), config, `{"no-console":[2]}`, `{"no-console":[2]}`)
	if len(got) != 1 || !strings.HasPrefix(got[0], "logs covered") {
		t.Errorf("compare = %q, want the rule covered", got)
	}
}

// TestAFolderTakenBackFromNodeModulesIsSaidNotLookedAt: no print is asked for there, so it is never covered without a
// word.
func TestAFolderTakenBackFromNodeModulesIsSaidNotLookedAt(t *testing.T) {
	config := takesPreset + `{ ignores: ["!**/node_modules/", "node_modules/*", "!node_modules/ours/"] }];` + "\n"
	got := answered(t, rootRule(), config, `{"no-console":[2]}`, `{"no-console":[2]}`)
	if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "logs covered") }) ||
		!slices.ContainsFunc(got, func(s string) bool {
			return strings.HasPrefix(s, "unseen ") && strings.Contains(s, "!node_modules/ours/")
		}) {
		t.Errorf("compare = %q, want the folder named as not looked at and nothing covered", got)
	}
}

// TestARuleHeldAsOffIsWeakerWithoutFiles: the config holds the rule, so a line can record it, with the file, the folders
// and the value in force.
func TestARuleHeldAsOffIsWeakerWithoutFiles(t *testing.T) {
	config := takesPreset + `{ rules: { "no-console": "off" } }];` + "\n"
	got := answered(t, rootRule(), config, `{"no-console":[0]}`, `{"no-console":[2]}`)
	want := []string{`logs weaker  {"severity":"off"}`}
	if !slices.Equal(got, want) {
		t.Errorf("compare = %q, want %q", got, want)
	}
}

// TestARuleTheConfigDoesNotHoldIsMissing is the other side: nothing sets the rule at all.
func TestARuleTheConfigDoesNotHoldIsMissing(t *testing.T) {
	config := "export default [{ rules: {} }];\n"
	got := answered(t, rootRule(), config, `{}`, `{"no-console":[2]}`)
	if !slices.Equal(got, []string{"logs missing"}) {
		t.Errorf("compare = %q, want the rule missing", got)
	}
}

// TestASettingNoRuleExplainsIsListedWithItsName: no rule is on the line, so only the setting's name says which one is
// meant.
func TestASettingNoRuleExplainsIsListedWithItsName(t *testing.T) {
	config := takesPreset + `{ rules: { "no-alert": "error" } }];` + "\n"
	got := answered(t, rootRule(), config, `{"no-console":[2],"no-alert":[2]}`, `{"no-console":[2]}`)
	if !slices.ContainsFunc(got, func(s string) bool {
		return strings.HasPrefix(s, " extra ") && strings.Contains(s, `"name":"no-alert"`)
	}) {
		t.Errorf("compare = %q, want the extra setting with its name", got)
	}
}

// TestABanHeldAsOffIsWeaker: ESLint keeps a rule's options where a later object gives the severity alone, so the print
// of a config that takes the built file and writes off still holds our marked member.
func TestABanHeldAsOffIsWeaker(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const syntax = "no-restricted-syntax"
	const imports = "no-restricted-imports"
	const ownText = takesPreset + `{ rules: { "no-restricted-syntax": "off", "no-restricted-imports": "off" } }];` + "\n"
	const packaged = "import team from \"team-config\";\n\nexport default [...team];\n"
	for _, c := range []struct {
		name, rule, options, printed, config string
		files                                []string
		// ts and other are the TypeScript print's rules and the JavaScript's, where they are not the row's own
		other, ts string
		missing   bool
	}{
		{name: "no files, own text", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			printed: `{"selector":"ForInStatement","message":"[dbg/in] no in"}`, config: ownText, files: nil},
		{name: "no files, a package", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			printed: `{"selector":"ForInStatement","message":"[dbg/in] no in"}`, config: packaged, files: nil},
		{name: "files, a package", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			printed: `{"selector":"ForInStatement","message":"[dbg/in] no in"}`, config: packaged, files: []string{"**/*.js", "**/*.ts"}},
		{name: "imports, a package", rule: imports, options: `{"paths":[{"name":"moment"}]}`,
			printed: `{"paths":[{"name":"moment","message":"[dbg/in]"}]}`, config: packaged, files: nil},
		{name: "another ban's member alone", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			printed: `{"selector":"WithStatement","message":"[dbg/with] no with"}`, config: packaged},
		{name: "on for JavaScript, not set for TypeScript", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			config: packaged, other: `{"` + syntax + `":[2,{"selector":"ForInStatement","message":"[dbg/in] no in"}]}`, ts: `{}`, missing: true},
		{name: "not set, another rule off", rule: syntax, options: `{"selector":"ForInStatement","message":"no in"}`,
			config: packaged, other: `{"no-console":[0]}`, ts: `{"no-console":[0]}`, missing: true},
	} {
		zero := 0
		ran := func(rules string) wire.Result {
			return wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}}
		}
		js, ts := c.other, c.ts
		if js == "" {
			js = `{"` + c.rule + `":[0,` + c.printed + `]}`
			ts = js
		}
		got := Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(c.config)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages: []packageEntries{{Entries: []packageEntry{{Files: c.files, PresetEntry: wire.PresetEntry{
				Key: c.rule + ":in", Target: "source", Severity: wire.SeverityError, Rules: []string{"in"},
				Options: wire.Value(c.options)}}}}},
			Printed: map[string][]wire.Result{"": {ran(js), ran(ts)}},
			Placed:  map[string][]wire.Result{},
		})
		weaker := len(got.Missing) == 0 && len(got.Lines) == 1 && got.Lines[0].Verdict == verdictWeaker
		missing := len(got.Missing) == 1 && len(got.Lines) == 0
		if c.missing && !missing || !c.missing && !weaker {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", c.name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}
