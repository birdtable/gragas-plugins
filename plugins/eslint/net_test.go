package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleThatIsOffForSomeFilesIsNotJudged: no probe answers what such a pattern names, so the rule gets a line that
// names it as weaker.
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
			if line.Rule == "debug" && line.Verdict == verdictWeaker {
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
	answer := func(object string) compareResponse {
		return e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n  " + object + ",\n];\n")}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
		})
	}
	const files = `files: ["**/*.test.ts"], `
	for _, object := range []string{
		`{ ` + files + `rules: quiet }`,
		`{ ` + files + `...quiet }`,
		`{ ` + files + `extends: [quiet] }`,
		`{ ` + files + `extends: [{ rules: {} }, quiet] }`,
		`{ ` + files + `rules: { ...quiet } }`,
		`{ ` + files + `rules }`,
		`{ files: ["src/**"], rules: quiet }`,
	} {
		if got := answer(object); len(got.Unseen) == 0 || len(got.Unread) != 0 {
			t.Errorf("not said to be unseen alone: %s: %v", object, got)
		}
	}
	for _, object := range []string{
		`{ ` + files + `rules: { "no-debugger": "off" } }`,
		`{ ` + files + `extends: [{ rules: { "no-debugger": "off" } }] }`,
	} {
		if got := notSeen(answer(object)); len(got) != 0 {
			t.Errorf("said of %s: %v", object, got)
		}
	}
}

// notSeen is everything compare could not say, unread and unseen together.
func notSeen(c compareResponse) []unreadFile { return slices.Concat(c.Unread, c.Unseen) }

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
	})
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
		if got := netOf(t, "export default [\n"+list+"\n];\n"); len(got.Unseen) == 0 || len(got.Unread) != 0 {
			t.Errorf("%s: unread %v, unseen %v", list, got.Unread, got.Unseen)
		}
	}
	for _, list := range []string{
		on + `{ ignores: ["dist/**"] }`,
		on + `globalIgnores([".gragas/presets/**", "**/node_modules/**"])`,
	} {
		if got := notSeen(netOf(t, `import { globalIgnores } from "eslint/config";`+"\nexport default [\n"+list+"\n];\n")); len(got) != 0 {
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
		got := netOf(t, text+"\n").Unseen
		if len(got) != 1 || !strings.Contains(got[0].Why, "switch a rule off for some files") {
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
		if got := notSeen(netOf(t, text+"\n")); len(got) != 0 {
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

// TestTheReadersInputsAreNotCovered: each sets a rule off where no print shows it.
func TestTheReadersInputsAreNotCovered(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	exit := 0
	printed := wire.Result{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(`{"rules":{"no-debugger":[2]}}`)}}
	ban := packageEntry{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"debug"}}}
	compare := func(name, text string) compareResponse {
		return e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Packages:    []packageEntries{{Folder: "", Entries: []packageEntry{ban}}},
			Config:      []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}},
			Own:         []wire.File{{Path: name}},
			Printed:     map[string][]wire.Result{"": {printed}},
		})
	}
	covered := func(got compareResponse) bool {
		return slices.ContainsFunc(got.Lines, func(l comparedLine) bool { return l.Rule == "debug" && l.Verdict == verdictCovered })
	}
	const on = "import quiet from \"quiet-pkg\";\nconst on = { rules: { \"no-debugger\": \"error\" } };\n"
	const cjs = "const quiet = require(\"quiet-pkg\");\nconst on = { rules: { \"no-debugger\": \"error\" } };\nmodule.exports = [on];\n"
	for name, text := range map[string]string{
		"a member":          on + "const shared = { base: quiet };\nexport default [on, shared.base];\n",
		"a short member":    on + "const shared = { quiet };\nexport default [on, shared.quiet];\n",
		"a member's spread": on + "const shared = { base: [quiet] };\nexport default [on, ...shared.base];\n",
		"a push":            cjs + "module.exports.push(quiet);\n",
		"an index":          cjs + "module.exports[1] = quiet;\n",
		"a second export":   cjs + "if (process.env.CI) module.exports = quiet;\n",
	} {
		file := "eslint.config.mjs"
		if strings.HasPrefix(text, "const quiet = require") {
			file = "eslint.config.cjs"
		}
		if got := compare(file, text); covered(got) {
			t.Errorf("%s: covered, and unseen %v", name, got.Unseen)
		}
	}
	for _, ignores := range []string{`["**"]`, `["**/*.js"]`} {
		got := compare("eslint.config.mjs", on+"export default [on, { basePath: \"src/legacy\", ignores: "+ignores+" }];\n")
		if covered(got) || len(got.Unseen) == 0 {
			t.Errorf("basePath with ignores %s: %v, %v", ignores, got.Lines, got.Unseen)
		}
	}
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": "off" } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": ["warn"] } }`,
		`{ basePath: "src/legacy", rules: { "no-debugger": 0 } }`,
	} {
		got := compare("eslint.config.mjs", on+"export default [on, "+object+"];\n")
		var lines []comparedLine
		for _, l := range got.Lines {
			if l.Rule == "debug" {
				lines = append(lines, l)
			}
		}
		if len(lines) != 1 || lines[0].Verdict != verdictWeaker || lines[0].Looser == nil || !*lines[0].Looser {
			t.Errorf("%s: want one weaker line that is looser, got %+v", object, lines)
		}
	}
}

// TestAWarningWhereOursWarnsIsTheSame: "warn" for some files takes nothing from a rule that only warns here.
func TestAWarningWhereOursWarnsIsTheSame(t *testing.T) {
	entry := packageEntry{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityWarning, Rules: []string{"dbg"}}}
	r := compareRequest{
		Config:   []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [{ files: [\"src/**\"], rules: { \"no-debugger\": \"warn\" } }];\n")}}},
		Packages: []packageEntries{{Entries: []packageEntry{entry}}},
	}
	covered := comparedLine{Rule: "dbg", Verdict: verdictCovered}
	if got := netted(r, "eslint.config.mjs", compareResponse{Lines: []comparedLine{covered}}); len(got.Lines) != 1 || got.Lines[0].Verdict != verdictCovered {
		t.Errorf("lines %+v, unseen %v", got.Lines, got.Unseen)
	}
}

// TestCompareFollowsAClosedListOfKeys: each of these may leave the rule out somewhere no print shows.
func TestCompareFollowsAClosedListOfKeys(t *testing.T) {
	const quiet = `import quiet from "quiet-pkg";` + "\n"
	const js = `import js from "@eslint/js";` + "\n"
	const on = `rules: { "no-debugger": "error" }`
	for _, text := range []string{
		`export default [{ files: ["*.js", "*.ts"], ` + on + ` }];`,
		`const some = ["**/*.js"]; export default [{ files: some, ` + on + ` }];`,
		`const files = ["**/*.js"]; export default [{ files, ` + on + ` }];`,
		`export default [{ files: pick(), ` + on + ` }];`,
		`const files = ["**/*"], ignores = ["**/*.test.ts"]; export default [{ files, ignores, ` + on + ` }];`,
		quiet + `export default [{ ` + on + ` }, { files: ["**/*.test.ts"], processor: quiet }];`,
		`export default [{ files: ["**/*.test.ts"], processor: { postprocess: () => [] } }];`,
		quiet + `export default [{ __proto__: quiet }];`,
		quiet + `export default [{ languageOptions: { parser: quiet } }];`,
		`import astroParser from "astro-eslint-parser";` + "\n" + quiet + `export default [{ files: ["**/*.astro"], languageOptions: { parser: astroParser, parserOptions: { parser: quiet.parser } } }];`,
		quiet + `function defineConfig(x) { return [...x, quiet]; } export default defineConfig([{ ` + on + ` }]);`,
		js + quiet + `Object.assign(js.configs.recommended, quiet); export default [js.configs.recommended];`,
		js + `const r = js.configs.recommended; r.files = ["a/**"]; export default [js.configs.recommended];`,
		js + `js.configs["recommended"].rules = {}; export default [js.configs.recommended];`,
	} {
		if got := netOf(t, text+"\n").Unseen; len(got) == 0 {
			t.Errorf("not said: %s", text)
		}
	}
	for _, text := range []string{
		`export default [{ name: "mine", files: ["**/*.ts"], languageOptions: { sourceType: "module", parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname } }, linterOptions: { reportUnusedDisableDirectives: "error" }, ` + on + ` }];`,
		js + `export default [js.configs.recommended, { plugins: { js } }];`,
		`import tseslint from "typescript-eslint";` + "\n" + `export default tseslint.config({ files: ["**/*.ts"], languageOptions: { parser: tseslint.parser } });`,
		`import tseslint from "typescript-eslint"; import astroParser from "astro-eslint-parser";` + "\n" + `export default [{ files: ["**/*.astro"], languageOptions: { parser: astroParser, parserOptions: { parser: tseslint.parser, extraFileExtensions: [".astro"], sourceType: "module" } } }];`,
	} {
		if got := notSeen(netOf(t, text+"\n")); len(got) != 0 {
			t.Errorf("%s: unread %v", text, got)
		}
	}
}

// TestCompareTakesAPluginByItsPackagesName: a stand-in registered under a plugin's prefix costs that prefix's rules alone.
func TestCompareTakesAPluginByItsPackagesName(t *testing.T) {
	ask := func(text string) []string {
		files, unsure := notFollowed([]wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(text)}}}, nil)
		if len(files) != 0 {
			t.Errorf("%s: not followed %v", text, files)
		}
		return unsure
	}
	for text, want := range map[string]string{
		`import react from "eslint-plugin-react"; export default [{ plugins: { react } }];`:                                           "",
		`import react from "eslint-plugin-react"; export default [{ plugins: { react: react } }];`:                                    "",
		`import x from "@s/eslint-plugin"; import y from "@s/eslint-plugin-y"; export default [{ plugins: { "@s": x, "@s/y": y } }];`: "",
		`import tseslint from "typescript-eslint"; export default [{ plugins: { "@typescript-eslint": tseslint.plugin } }];`:          "",
		`import react from "eslint-plugin-other"; export default [{ plugins: { react } }];`:                                           "react",
		`const react = { rules: {} }; export default [{ plugins: { react } }];`:                                                       "react",
		`export default [{ plugins: { react: make() } }];`:                                                                            "react",
		`import react from "eslint-plugin-react"; react.rules = {}; export default [{ plugins: { react } }];`:                         "react",
		`import all from "x"; export default [{ plugins: all }];`:                                                                     "*",
	} {
		if got := strings.Join(ask(text), " "); got != want {
			t.Errorf("%s: unsure %q, want %q", text, got, want)
		}
	}
	r := compareRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{Rules: []string{"no-debugger", "react/x", "vue/y"}}}}}}
	if got := prefixesOfOurs(r, []string{"react"}); !slices.Equal(got, []string{"react"}) {
		t.Errorf("prefixes %v", got)
	}
}

// TestCompareFollowsAFilesPatternOnlyWhereItTakesEveryFile: the probes may match a pattern that leaves other files out,
// and a rule set there alone would read covered. A pattern is followed where it takes every file of an extension or of
// a folder, or matches no probe.
func TestCompareFollowsAFilesPatternOnlyWhereItTakesEveryFile(t *testing.T) {
	answer := func(files string) compareResponse {
		return netOf(t, "export default [\n  { files: "+files+`, rules: { "no-debugger": "error" } },`+"\n];\n")
	}
	for _, files := range []string{
		`["**/!(*.test).{js,ts}"]`,
		`["**/[!_]*.js", "**/[!_]*.ts"]`,
		`["**/p*.js", "**/p*.ts"]`,
		`["./*.js", "./*.ts"]`,
		`["./probe.js", "./probe.ts"]`,
		`["{*.js,*.ts,x/y}"]`,
		`["**/*.stories.ts"]`,
		`["src/*.js"]`,
	} {
		if len(answer(files).Unseen) == 0 {
			t.Errorf("not said to be unseen: %s", files)
		}
	}
	for _, files := range []string{
		`["**/*.js"]`, `["**/*.{js,ts}"]`, `["**"]`, `["**/*"]`, `["src/**"]`, `[".github/**/*.js"]`, `["src/**/*.js"]`,
		`["**/*.test.ts"]`, `["**/*.gen.{js,ts}"]`,
	} {
		if got := notSeen(answer(files)); len(got) != 0 {
			t.Errorf("said of %s: %v", files, got)
		}
	}
}

// TestCompareTakesThePlacedFileByItsWholePath: another project's placed file is not ours, and ESLint's own languages
// are the only ones followed.
func TestCompareTakesThePlacedFileByItsWholePath(t *testing.T) {
	for _, text := range []string{
		`import built from "../other/.gragas/presets/eslint/eslint.config.mjs"; export default [...built];`,
		`import built from "./vendor/.gragas/presets/eslint/eslint.config.mjs"; export default [...built];`,
		`import built from "pkg/.gragas/presets/eslint/eslint.config.mjs"; export default built;`,
		`module.exports = require("./vendor/.gragas/presets/eslint/eslint.config.mjs");`,
		`export default [{ language: "json/json" }];`,
	} {
		if len(netOf(t, text+"\n").Unseen) == 0 {
			t.Errorf("not said to be unseen: %s", text)
		}
	}
	for _, text := range []string{
		`import built from "./.gragas/presets/eslint/eslint.config.mjs"; export default built;`,
		`export default [{ language: "@/js" }];`,
		`import js from "@eslint/js"; export default [{ plugins: { js }, language: "js/js" }];`,
	} {
		if got := notSeen(netOf(t, text+"\n")); len(got) != 0 {
			t.Errorf("%s: unread %v", text, got)
		}
	}
}

// TestCompareGivesTheirsOnEveryWeakerLine: a weaker line says the project's whole value, a rule that is off too, one
// line for the folders that hold one value, so that it can be recorded and a later, looser one told from it.
func TestCompareGivesTheirsOnEveryWeakerLine(t *testing.T) {
	theirs := func(got compareResponse) []string {
		var out []string
		for _, l := range got.Lines {
			if l.Verdict != verdictWeaker {
				continue
			}
			b, err := json.Marshal(l.Theirs)
			if err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%q %s", l.Folders, b))
		}
		return out
	}
	const on = `{"no-debugger":[2]}`
	config := "export default [{ rules: { \"no-debugger\": \"error\" } }, { files: [\"a/**\", \"b/**\", \"c/**\"], rules: {} }];\n"
	got := theirs(printedIn(t, config, map[string]string{"": on, "a": `{"no-debugger":[0]}`, "b": `{"no-debugger":[1]}`, "c": `{}`}))
	want := []string{`["a" "c"] {"severity":"off"}`, `["b"] {"severity":"warning"}`}
	if !slices.Equal(got, want) {
		t.Errorf("folders the config names: %q, want %q", got, want)
	}
	// a rule switched off for some files that no print is of: the values as they are written
	config = "export default [{ rules: { \"no-debugger\": \"error\" } }, { files: [\"**/*.test.ts\"], rules: { \"no-debugger\": \"off\" } }];\n"
	got = theirs(printedIn(t, config, map[string]string{"": on}))
	want = []string{`[""] {"written":[{"value":"\"off\"","where":["files: [\"**/*.test.ts\"]"]}]}`}
	if !slices.Equal(got, want) {
		t.Errorf("written values: %q, want %q", got, want)
	}
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	zero := 0
	run := wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":{"no-debugger":[0]}}`)}}
	got = theirs(Eslint{p}.compare(compareRequest{
		ToolVersion: "10.16.0",
		Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [];\n")}}},
		Own:         []wire.File{{Path: "eslint.config.mjs"}},
		Packages: []packageEntries{{Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source",
			Severity: wire.SeverityError, Rules: []string{"dbg"}}, Files: []string{"**/*.js"}}}}},
		Printed: map[string][]wire.Result{"": {run, run}},
	}))
	want = []string{`[""] {"severity":"off"}`}
	if !slices.Equal(got, want) {
		t.Errorf("off for the files of its scope: %q, want %q", got, want)
	}
}

// TestCompareChangesTheirsWhenLoosenedFurther: a weaker line is recorded by its rule, folder and theirs, so a config
// loosened further has to give another one of these, or the record still matches.
func TestCompareChangesTheirsWhenLoosenedFurther(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	type at struct{ js, ts string }
	weaker := func(config string, severity wire.Severity, key, value, options string, scope, folders []string, printed map[string]at) []string {
		t.Helper()
		zero := 0
		run := func(rules string) wire.Result {
			return wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}}
		}
		results := map[string][]wire.Result{}
		for dir, r := range printed {
			results[dir] = []wire.Result{run(r.js), run(r.ts)}
		}
		entry := wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{"r"}}
		if value != "" {
			entry.Value = wire.Value(value)
		}
		if options != "" {
			entry.Options = wire.Value(options)
		}
		var packages []packageEntries
		for _, folder := range folders {
			packages = append(packages, packageEntries{Folder: folder, Entries: []packageEntry{{PresetEntry: entry, Files: scope}}})
		}
		got := Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    packages,
			Printed:     results,
		})
		var out []string
		for _, l := range got.Lines {
			if l.Verdict == verdictWeaker {
				for _, folder := range l.Folders {
					out = append(out, folder+" "+jsonOf(l.Theirs.(map[string]any)))
				}
			}
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	both := func(rules string) at { return at{rules, rules} }
	const plain = "export default [{ rules: {} }];\n"
	const off, warn, on = `{"no-debugger":[0]}`, `{"no-debugger":[1]}`, `{"no-debugger":[2]}`
	lines := func(rules string) string { return `{"max-lines":[2,` + rules + `]}` }
	quiet := func(files, value string) string {
		return `export default [{ rules: {} }, { files: [` + files + `], rules: { "no-debugger": ` + value + ` } }];` + "\n"
	}
	const a = "export default [{ rules: {} }, { files: [\"a/**\"], rules: {} }];\n"
	root := []string{""}
	based := func(base string) string {
		return `export default [{ rules: {} }, { basePath: "` + base + `", rules: { "no-debugger": 0 } }];` + "\n"
	}
	twice := func(first, second string) string {
		object := func(value string) string {
			return `{ files: ["**/*.test.ts"], rules: { "no-debugger": ` + value + ` } }`
		}
		return "export default [{ rules: {} }, " + object(first) + ", " + object(second) + "];\n"
	}
	const ban = `[{"selector":"WithStatement","message":"no with"}]`
	banned := func(level string) string {
		return `{"no-restricted-syntax":[` + level + `,{"selector":"WithStatement","message":"no with"}]}`
	}
	const marked = `{"no-restricted-syntax":[2,{"selector":"WithStatement","message":"[dbg/with] no with"}]}`
	extended := func(files, inner string) string {
		return `export default [{ rules: {} }, { files: [` + files + `], extends: [{ ` + inner + `rules: { "no-debugger": "off" } }] }];` + "\n"
	}
	for name, c := range map[string]struct {
		severity       wire.Severity
		key, value     string
		options        string
		scope, folders []string
		before, after  string
		first, further map[string]at
	}{
		"a folder below a lower package": {key: "no-debugger", folders: root, before: a, after: a,
			first: map[string]at{"": both(warn), "a": both(warn)}, further: map[string]at{"": both(warn), "a": both(off)}},
		"off for some files beside a lower rule": {key: "no-debugger", folders: root, before: plain, after: quiet(`"**/*.test.ts"`, `"off"`),
			first: map[string]at{"": both(warn)}, further: map[string]at{"": both(warn)}},
		"off in another package": {key: "no-debugger", folders: []string{"apps/a", "apps/b"}, before: plain, after: quiet(`"apps/b/**/*.test.ts"`, `"off"`),
			first:   map[string]at{"apps/a": both(warn), "apps/b": both(on)},
			further: map[string]at{"apps/a": both(warn), "apps/b": both(on)}},
		"a value of the other kind": {key: "max-lines", value: "300", folders: root, before: plain, after: plain,
			first: map[string]at{"": both(lines("400"))}, further: map[string]at{"": {lines("400"), lines("9999")}}},
		"a level of the other kind": {key: "no-debugger", folders: root, before: plain, after: plain,
			first: map[string]at{"": {warn, on}}, further: map[string]at{"": both(warn)}},
		"off in the other kind too": {key: "no-debugger", scope: []string{"**/*.ts"}, folders: root, before: plain, after: plain,
			first: map[string]at{"": {on, off}}, further: map[string]at{"": both(off)}},
		"one pattern more": {key: "no-debugger", folders: root, before: quiet(`"**/*.test.ts"`, `"off"`),
			after: quiet(`"**/*.test.ts", "**/*.bench.ts"`, `"off"`),
			first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"an ignores taken out": {key: "no-debugger", folders: root, before: quiet(`"**/*.bench.ts"], ignores: ["apps/a/**"`, `"off"`),
			after: quiet(`"**/*.bench.ts"`, `"off"`), first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"a list in a list that loses one": {key: "no-debugger", folders: root, before: quiet(`["**/*.bench.ts", "apps/a/**"]`, `"off"`),
			after: quiet(`["**/*.bench.ts"]`, `"off"`), first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"another basePath": {key: "no-debugger", folders: root, before: based("src/legacy"), after: based("src"),
			first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"two objects swapped": {key: "no-debugger", folders: root, before: twice(`"off"`, `"warn"`), after: twice(`"warn"`, `"off"`),
			first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"an ignores inside extends taken out": {key: "no-debugger", folders: root, before: extended(`"**/*.bench.ts"`, `ignores: ["apps/a/**"], `),
			after: extended(`"**/*.bench.ts"`, ""), first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"the files around extends wider": {key: "no-debugger", folders: root, before: extended(`"apps/a/**"`, `files: ["**/*.bench.ts"], `),
			after: extended(`"**/*.ts"`, `files: ["**/*.bench.ts"], `), first: map[string]at{"": both(on)}, further: map[string]at{"": both(on)}},
		"a folder's ban without our mark beside ours": {key: "no-restricted-syntax:with", options: ban, folders: root, before: a, after: a,
			first: map[string]at{"": both(marked), "a": both(banned("2"))}, further: map[string]at{"": both(marked), "a": both(banned("0"))}},
		"a ban without our mark": {key: "no-restricted-syntax:with", value: "", options: ban, folders: root, before: plain, after: plain,
			first: map[string]at{"": {banned("1"), banned("2")}}, further: map[string]at{"": both(banned("1"))}},
	} {
		severity := c.severity
		if severity == "" {
			severity = wire.SeverityError
		}
		was := weaker(c.before, severity, c.key, c.value, c.options, c.scope, c.folders, c.first)
		is := weaker(c.after, severity, c.key, c.value, c.options, c.scope, c.folders, c.further)
		if !slices.ContainsFunc(is, func(line string) bool { return !slices.Contains(was, line) }) {
			t.Errorf("%s: no new line: %q, then %q", name, was, is)
		}
	}
}

// TestCompareSaysNoLineBesideAMissingRule: gragas lets a missing rule pass where a recorded weaker line of it holds in
// the folder, so the line of what is written out must not name a package the rule is missing in.
func TestCompareSaysNoLineBesideAMissingRule(t *testing.T) {
	const on, off = `{"no-debugger":[2]}`, `{"no-debugger":[0]}`
	config := "export default [{ rules: {} }, { files: [\"**/*.bench.ts\"], rules: { \"no-debugger\": \"off\" } }];\n"
	got := printedIn(t, config, map[string]string{"": `{}`})
	if len(got.Missing) != 1 || len(got.Lines) != 0 {
		t.Errorf("not held at the root: missing %+v, lines %+v", got.Missing, got.Lines)
	}
	// held as off it is not missing, so its own line and the one of what is written out both stand
	if got = printedIn(t, config, map[string]string{"": off}); len(got.Missing) != 0 || len(got.Lines) != 2 {
		t.Errorf("off at the root: missing %+v, lines %+v", got.Missing, got.Lines)
	}
	if got = printedIn(t, config, map[string]string{"": on}); len(got.Lines) != 1 {
		t.Errorf("on at the root: lines %+v", got.Lines)
	}
}

// TestCompareCoversABanWhereItsScopeHoldsIt: ESLint replaces a rule's list, so a ban of ours is held where each probed
// file of its own scope holds it, and a file outside that scope says nothing of it.
func TestCompareCoversABanWhereItsScopeHoldsIt(t *testing.T) {
	const marked = `{"no-restricted-syntax":[2,{"selector":"WithStatement","message":"[dbg/with] no with"}]}`
	const other = `{"no-restricted-syntax":[2,{"selector":"DebuggerStatement"}]}`
	const two = `{"no-restricted-syntax":[2,{"selector":"WithStatement","message":"[dbg/with] no with"},{"selector":"ForInStatement","message":"[dbg/in] no in"}]}`
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	ran := func(rules string) wire.Result {
		zero := 0
		return wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}}
	}
	ban := func(name, selector string, files ...string) packageEntry {
		return packageEntry{Files: files, PresetEntry: wire.PresetEntry{Key: "no-restricted-syntax:" + name, Target: "source",
			Severity: wire.SeverityError, Rules: []string{name},
			Options: wire.Value(`{"selector":"` + selector + `","message":"no ` + name + `"}`)}}
	}
	all, typed := ban("with", "WithStatement"), ban("in", "ForInStatement", "**/*.ts")
	compared := func(config string, entries []packageEntry, printed map[string][]wire.Result) compareResponse {
		return Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    []packageEntries{{Entries: entries}},
			Printed:     printed,
			Placed:      map[string][]wire.Result{},
		})
	}
	coveredIn := func(got compareResponse, rule, folder string) bool {
		return slices.ContainsFunc(got.Lines, func(l comparedLine) bool {
			return l.Verdict == verdictCovered && l.Rule == rule && slices.Contains(l.Folders, folder)
		})
	}
	const plain = "export default [{ rules: {} }];\n"
	for name, printed := range map[string][]wire.Result{
		"another list for TypeScript": {ran(marked), ran(other)},
		"another list for JavaScript": {ran(other), ran(marked)},
	} {
		got := compared(plain, []packageEntry{all}, map[string][]wire.Result{"": printed})
		if len(got.Missing) != 1 || coveredIn(got, "with", "") {
			t.Errorf("%s: missing %+v, lines %q", name, got.Missing, linesOf(got.Lines))
		}
	}
	got := compared("export default [{ rules: {} }, { files: [\"a/**\"], rules: {} }];\n", []packageEntry{all},
		map[string][]wire.Result{"": {ran(marked), ran(marked)}, "a": {ran(marked), ran(other)}})
	if coveredIn(got, "with", "") || coveredIn(got, "with", "a") {
		t.Errorf("another list in a folder: lines %q", linesOf(got.Lines))
	}
	got = compared(plain, []packageEntry{all, typed}, map[string][]wire.Result{"": {ran(marked), ran(two)}})
	if len(got.Missing) != 0 || !coveredIn(got, "with", "") || !coveredIn(got, "in", "") {
		t.Errorf("a ban for TypeScript alone beside one for all: missing %+v, lines %q", got.Missing, linesOf(got.Lines))
	}
	const low = `{"no-restricted-syntax":[1,{"selector":"WithStatement","message":"[dbg/with] no with"}]}`
	const bare = `{"no-restricted-syntax":[2,{"selector":"WithStatement","message":"no with"}]}`
	const folders = "export default [{ rules: {} }, { files: [\"a/**\"], rules: {} }];\n"
	weakerIn := func(got compareResponse, folder string) string {
		var out []string
		for _, l := range got.Lines {
			if l.Verdict == verdictWeaker && slices.Contains(l.Folders, folder) {
				out = append(out, jsonOf(l.Theirs.(map[string]any)))
			}
		}
		return strings.Join(out, " ")
	}
	for name, printed := range map[string][]wire.Result{
		"warn marked for JavaScript": {ran(low), ran(bare)},
		"warn marked for TypeScript": {ran(bare), ran(low)},
	} {
		got := compared(plain, []packageEntry{all}, map[string][]wire.Result{"": printed})
		if coveredIn(got, "with", "") || weakerIn(got, "") == "" {
			t.Errorf("%s: missing %+v, lines %q", name, got.Missing, linesOf(got.Lines))
		}
		below := func(there []wire.Result) string {
			return weakerIn(compared(folders, []packageEntry{all}, map[string][]wire.Result{"": {ran(marked), ran(marked)}, "a": there}), "a")
		}
		taken := []wire.Result{ran(low), ran(other)}
		if string(printed[0].Stdout.Data) == `{"rules":`+bare+`}` {
			taken = []wire.Result{ran(other), ran(low)}
		}
		if was, is := below(printed), below(taken); was == "" || was == is {
			t.Errorf("%s in a folder: %q, then without the unmarked ban %q", name, was, is)
		}
	}
	got = compared(plain, []packageEntry{all}, map[string][]wire.Result{"": {ran(marked), ran(bare)}})
	if !coveredIn(got, "with", "") || len(got.Missing) != 0 {
		t.Errorf("at error both, one unmarked: missing %+v, lines %q", got.Missing, linesOf(got.Lines))
	}
}
