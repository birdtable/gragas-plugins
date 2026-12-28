package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleThatIsOffForSomeFilesIsNotJudged: no probe answers what such a pattern names, so the rule gets a line that
// names it and gives no looser.
func TestARuleThatIsOffForSomeFilesIsNotJudged(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	exit := 0
	printed := wire.Result{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(`{"rules":{"no-debugger":[2]}}`)}}
	ban := packageEntry{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"debug"}}}
	judged := func(object string) bool {
		got := e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Packages:    []packageEntries{{Folder: "", Entries: []packageEntry{ban}}},
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n  " + object + ",\n];\n")}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Printed:     map[string][]wire.Result{"": {printed}},
		})
		for _, line := range got.Lines {
			if line.Rule == "debug" && line.Verdict != verdictCovered && line.Looser == nil {
				return false
			}
		}
		return true
	}
	const off = `rules: { "no-debugger": "off" }`
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], ` + off + ` }`,
		`{ files: ["src/**/legacy/**"], rules: { "no-debugger": 0 } }`,
		`{ files: ["**/*.test.ts"], rules: { 'no-debugger': ["warn"] } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": level } }`,
		`{ files: ["**/*.test.ts"], extends: [{ ` + off + ` }] }`,
		`{ files: tests, ` + off + ` }`,
		`{ files, ` + off + ` }`,
		`{ ["fi" + "les"]: ["a/**"], ` + off + ` }`,
		"{ files: [`${dir}/**`], " + off + " }",
	} {
		if judged(object) {
			t.Errorf("no line says the rule is not judged: %s", object)
		}
	}
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": "error" } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": [2, {}] } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-alert": "off" } }`,
		`{ files: ["src/**"], ` + off + ` }`,
		`{ ` + off + ` }, { files: ["**/*.test.ts"], rules: {} }`,
		`{ ignores: ["**/*.gen.ts"] }, { ` + off + ` }`,
		`{ settings: { files: tests }, ` + off + ` }`,
	} {
		if !judged(object) {
			t.Errorf("the rule is said not to be judged: %s", object)
		}
	}
}

// TestCompareSaysAnObjectItCannotRead: an object for files no probe answers, whose rules are not written out in it, is
// unread. Risk: a rule that is off there reads as covered.
func TestCompareSaysAnObjectItCannotRead(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	unread := func(object string) int {
		return len(e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n  " + object + ",\n];\n")}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
		}).handed().Unread)
	}
	const files = `files: ["**/*.test.ts"], `
	for _, object := range []string{
		`{ ` + files + `rules: quiet }`,
		`{ ` + files + `...quiet }`,
		`{ ` + files + `extends: [quiet] }`,
		`{ ` + files + `extends: [{ rules: {} }, quiet] }`,
		`{ ` + files + `rules: { ...quiet } }`,
		`{ ` + files + `rules }`,
	} {
		if unread(object) != 1 {
			t.Errorf("not said to be unread: %s", object)
		}
	}
	for _, object := range []string{
		`{ ` + files + `rules: { "no-debugger": "off" } }`,
		`{ ` + files + `extends: [{ rules: { "no-debugger": "off" } }] }`,
		`{ files: ["src/**"], rules: quiet }`,
	} {
		if unread(object) != 0 {
			t.Errorf("said to be unread: %s", object)
		}
	}
}

// netOf is compare of a config alone, with no print.
func netOf(t *testing.T, text string) compareResponse {
	t.Helper()
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	return Eslint{p}.compare(compareRequest{
		ToolVersion: "10.16.0",
		Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(text)}}},
		Own:         []wire.File{{Path: "eslint.config.mjs"}},
	}).handed()
}

func TestCompareSaysIgnoredFilesAndQuotedKeys(t *testing.T) {
	const on = `{ rules: { "no-debugger": "error" } },`
	for _, list := range []string{
		on + `{ files: ["**/*.test.ts"], "rules": quiet }`,
		on + `{ files: ["**/*.test.ts"], ["rules"]: quiet }`,
		on + `{ files: ["**/*.test.ts"], "extends": [quiet] }`,
		on + `{ files: ["**/*.test.ts"], "rules": { "no-debugger": "off", ...quiet } }`,
		on + `{ ignores: ["**/*.test.ts"] }`,
		on + `globalIgnores(["**/*.test.ts"])`,
		on + `{ ignores: ["src/legacy/old.ts"] }`,
		`{ ignores: ["**/*.test.ts"], rules: { "no-debugger": "error" } }`,
	} {
		if got := netOf(t, "export default [\n"+list+"\n];\n").Unread; len(got) != 1 {
			t.Errorf("%s: unread %v", list, got)
		}
	}
	for _, list := range []string{
		on + `{ ignores: ["dist/**"] }`,
		on + `globalIgnores([".gragas/presets/**", "**/node_modules/**"])`,
	} {
		if got := netOf(t, "export default [\n"+list+"\n];\n").Unread; len(got) != 0 {
			t.Errorf("%s: unread %v", list, got)
		}
	}
}

func TestCompareCoversNothingBesideAPackagesObject(t *testing.T) {
	const quiet = `import quiet from "quiet-pkg";` + "\n"
	const ours = `import built from "./.gragas/presets/eslint/eslint.config.mjs";` + "\n"
	const js = `import js from "@eslint/js";` + "\n"
	for _, text := range []string{
		quiet + `export default [quiet];`,
		quiet + `export default [...quiet];`,
		quiet + `export default quiet;`,
		quiet + `const shared = [quiet]; export default [...shared];`,
		quiet + `export default defineConfig([{ extends: [quiet] }]);`,
		quiet + `export default [{ ...quiet.configs.recommended }];`,
		js + `export default [{ plugins: { js }, extends: ["js/recommended"] }];`,
		js + `export default [js.configs.other];`,
		`const quiet = require("quiet-pkg"); module.exports = [quiet];`,
		`module.exports = require("quiet-pkg");`,
		quiet + `export default [process.env.CI && quiet];`,
		quiet + `export default [process.env.CI ? quiet : {}];`,
		quiet + `export default [...(process.env.CI ? quiet : [])];`,
		quiet + `export default [Object.assign({}, quiet)];`,
		quiet + `export default [structuredClone(quiet)];`,
		quiet + `export default [...Array.from(quiet)];`,
		quiet + `const cfg = {}; cfg.rules = quiet; export default [cfg];`,
		quiet + `const cfg = [{}]; cfg[0].rules = quiet; export default [...cfg];`,
		`const cfg = { rules: {} }; cfg.rules["no-debugger"] = "off"; export default [cfg];`,
		quiet + `const cfg = {}; Object.assign(cfg, quiet); export default [cfg];`,
	} {
		got := netOf(t, text+"\n").Unread
		if len(got) != 1 || !strings.Contains(got[0].Why, "switches a rule off for some files") {
			t.Errorf("%s: unread %v", text, got)
		}
	}
	for _, text := range []string{
		ours + `export default [...built];`,
		ours + js + `export default [js.configs.recommended, ...built, js.configs.all];`,
		js + `import { defineConfig } from "eslint/config"; import globals from "globals";` +
			` export default defineConfig([js.configs.recommended, { languageOptions: { globals: { ...globals.node } } }]);`,
		quiet + `export default [{ plugins: { quiet }, rules: {} }];`,
	} {
		if got := netOf(t, text+"\n").Unread; len(got) != 0 {
			t.Errorf("%s: unread %v", text, got)
		}
	}
}

// linesOf is compare's lines as words: the rule, its verdict, whether looser and its folders.
func linesOf(lines []comparedLine) []string {
	var out []string
	for _, l := range lines {
		looser := "?"
		if l.Looser != nil {
			looser = fmt.Sprint(*l.Looser)
		}
		out = append(out, fmt.Sprintf("%s %s %s %q", l.Rule, l.Verdict, looser, l.Folders))
	}
	return out
}

// printedIn is compare of a config with a print of the root and of each folder given, each the same for both probes.
func printedIn(t *testing.T, config string, rules map[string]string) compareResponse {
	t.Helper()
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	printed := map[string][]wire.Result{}
	for dir, r := range rules {
		zero := 0
		run := wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + r + `}`)}}
		printed[dir] = []wire.Result{run, run}
	}
	return Eslint{p}.compare(compareRequest{
		ToolVersion: "10.16.0",
		Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}},
		Own:         []wire.File{{Path: "eslint.config.mjs"}},
		Packages:    []packageEntries{{Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"dbg"}}}}}},
		Printed:     printed,
	})
}

// TestCompareSaysAKnownDifferenceAsALine: a rule off under a folder is a line with the rule and the folder, and beside
// a package's object that line stands with the unseen row.
func TestCompareSaysAKnownDifferenceAsALine(t *testing.T) {
	const on, off = `{"no-debugger":[2]}`, `{"no-debugger":[0]}`
	config := "export default [{ rules: { \"no-debugger\": \"error\" } }, { files: [\"src/**\"], rules: { \"no-debugger\": \"off\" } }];\n"
	for _, c := range []struct {
		config string
		beside int
	}{{config, 0}, {`import quiet from "quiet-pkg";` + "\n" + strings.Replace(config, "}];", "}, quiet];", 1), 1}} {
		got := printedIn(t, c.config, map[string]string{"": on, "src": off})
		if want := []string{`dbg weaker true ["src"]`}; !slices.Equal(linesOf(got.Lines), want) || len(got.Unread) != 0 || len(got.Unseen) != c.beside {
			t.Errorf("lines %q, unread %v, unseen %v", linesOf(got.Lines), got.Unread, got.Unseen)
		}
	}
}

// TestCompareCoversNothingBesideWhatItDoesNotSee: hidden rules, ignored files and an ignored folder each take
// "covered" away.
func TestCompareCoversNothingBesideWhatItDoesNotSee(t *testing.T) {
	const on = `{"no-debugger":[2]}`
	for _, object := range []string{
		`{ ignores: ["**/*.test.ts"] }`,
		`{ ignores: ["src/legacy/**"] }`,
		`{ files: ["**/*.test.ts"], rules: quiet }`,
	} {
		got := printedIn(t, "export default [{ rules: { \"no-debugger\": \"error\" } }, "+object+"];\n", map[string]string{"": on})
		if len(got.Lines) != 0 || len(got.Unread) != 0 || len(got.Unseen) == 0 {
			t.Errorf("%s: lines %q, unread %v, unseen %v", object, linesOf(got.Lines), got.Unread, got.Unseen)
		}
	}
}
