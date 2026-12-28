package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func conf(path, text string) []wire.Config {
	return []wire.Config{{Path: path, Data: &wire.Bytes{Data: []byte(text)}}}
}

func TestConfig(t *testing.T) {
	for _, c := range [][2]string{
		{".prettierrc", "semi: false\n"},
		{".prettierrc.json", `{"$schema": "x", "printWidth": 100, "overrides": [{"files": "*.ts", "options": {"semi": false}}]}`},
		{".prettierrc.toml", "tabWidth = 4\n"},
		{"package.json", `{"name": "a", "prettier": {"useTabs": true}}`},
		{"package.json", `{"name": "a"}`},
	} {
		if _, err := readConfig(conf(c[0], c[1])); err != nil {
			t.Errorf("%s %q: %v", c[0], c[1], err)
		}
	}
	for _, c := range [][2]string{
		{".prettierrc", "rangeStart: 4\n"},
		{".prettierrc", "rangeEnd: 4\n"},
		{".prettierrc", "plugins: [x]\n"},
		{".prettierrc", "parser: babel\n"},
		{".prettierrc", "filepath: a.ts\n"},
		{".prettierrc", "requirePragma: true\n"},
		{".prettierrc", "checkIgnorePragma: true\n"},
		{".prettierrc", `"@scope/config"`},
		{".prettierrc", "overrides:\n  - files: a.ts\n    options:\n      requirePragma: true\n"},
		{"package.json", `{"prettier": "@scope/config"}`},
		{"package.yaml", "prettier: {}\n"},
		{".prettierrc.js", "module.exports = {}\n"},
		{"prettier.config.mjs", "export default {}\n"},
		{".prettierrc.json5", "{}"},
		{"sub/.prettierrc", "semi: false\n"},
	} {
		if _, err := readConfig(conf(c[0], c[1])); err == nil {
			t.Errorf("%s %q is not refused", c[0], c[1])
		}
	}
	two := append(conf(".prettierrc", "semi: false\n"), conf(".prettierrc.json", "{}")...)
	if _, err := readConfig(two); err == nil {
		t.Error("a second config is not refused")
	}
	// A package file with no "prettier" key stands beside the config, at the root and below.
	beside := append(conf("package.json", `{"name": "a"}`), conf("sub/package.json", `{"name": "b"}`)...)
	beside = append(beside, conf("package.yaml", "name: a\n")...)
	beside = append(beside, conf(".prettierrc", "semi: false\n")...)
	if got, err := readConfig(beside); err != nil || got != "{\"semi\":false}\n" {
		t.Errorf("package files beside the config: %q %v", got, err)
	}
}

func plan(fixtures ...string) wire.PlanRequest {
	return wire.PlanRequest{ToolVersion: "3.9.10", Target: "source", For: wire.ForRun, Fixtures: fixtures}
}

// TestPlan: every run says which config it takes, names files after --, and the ignore lists stand unnamed.
func TestPlan(t *testing.T) {
	got, err := Prettier{}.Plan(plan("a.ts", ".gitignore", "d/.prettierignore"))
	if err != nil {
		t.Fatal(err)
	}
	argv := got.Steps[0].Run.Argv
	if !slices.Contains(argv, "--no-config") || !slices.Contains(argv, "--no-editorconfig") || !slices.Equal(argv[len(argv)-2:], []string{"--", "./a.ts"}) {
		t.Errorf("argv %q", argv)
	}
	for _, f := range []string{"!a.ts", "-a.ts", "d/[id].ts", "node_modules/a.ts", ".prettierrc.js", "package.yaml", "a.css", "a\nb.ts"} {
		if _, err := (Prettier{}).Plan(plan("ok.ts", f)); err == nil {
			t.Errorf("the fixture %q is not refused", f)
		}
	}
}

func ran(exit int, stdout, stderr string, files ...wire.File) wire.Result {
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Files: files}
}

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

// TestFindings: a clean answer and a named difference are read, and anything else did not run.
func TestFindings(t *testing.T) {
	a, b := file("a.ts", "const a = 1;\n"), file("b.ts", "// prettier-ignore\nconst b  = 1;\n")
	clean := "Checking formatting...\n" + cleanLine + "\n"
	find := func(run wire.Result) wire.FindingsResponse {
		got, err := Prettier{}.Findings(wire.FindingsRequest{ToolVersion: "3.9.10", Fixtures: []string{"a.ts", "b.ts"}, Have: []wire.Result{run}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := find(ran(0, clean, "", a, b)); !got.Ran || len(got.Findings) != 1 || got.Findings[0].Line != 1 {
		t.Errorf("clean with an ignore comment: %+v", got)
	}
	one := find(ran(1, "Checking formatting...\n", "[warn] a.ts\n[warn] Code style issues found in the above file. Run Prettier with --write to fix.\n", a, b))
	if !one.Ran || len(one.Findings) != 2 {
		t.Errorf("one difference: %+v", one)
	}
	for name, run := range map[string]wire.Result{
		"no sentence":   ran(0, "", "", a, b),
		"error":         ran(2, clean, "[error] a.ts: SyntaxError: secret line\n", a, b),
		"count off":     ran(1, "Checking formatting...\n", "[warn] a.ts\n[warn] Code style issues found in 2 files. Run Prettier with --write to fix.\n", a, b),
		"no count":      ran(1, "Checking formatting...\n", "[warn] a.ts\n", a, b),
		"other name":    ran(1, "Checking formatting...\n", "[warn] c.ts\n[warn] Code style issues found in the above file.\n", a, b),
		"other warning": ran(0, clean, "[warn] Ignored unknown option\n", a, b),
		"file gone":     ran(0, clean, "", a),
		"other line":    ran(0, "a.ts 1ms\n"+clean, "", a, b),
	} {
		got := find(run)
		if got.Ran || strings.Contains(got.Why, "secret") {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// A package.json with a config of its own is not checked, unless it is the config of the run.
func TestPackageConfig(t *testing.T) {
	clean := "Checking formatting...\n" + cleanLine + "\n"
	for _, c := range []struct {
		name, text string
		config     []wire.Config
		ran        bool
	}{
		{"package.json", `{"name": "x"}`, nil, true},
		{"a/package.json", `{"prettier": {"semi": false}}`, nil, false},
		{"a/package.json", `not JSON`, nil, false},
		{"package.json", `{"prettier": {}}`, conf("package.json", `{"prettier": {}}`), true},
	} {
		got, err := Prettier{}.Findings(wire.FindingsRequest{ToolVersion: "3.9.10", Config: c.config, Fixtures: []string{c.name}, Have: []wire.Result{ran(0, clean, "", file(c.name, c.text))}})
		if err != nil || got.Ran != c.ran {
			t.Errorf("%s %s: %+v %v", c.name, c.text, got, err)
		}
	}
}
