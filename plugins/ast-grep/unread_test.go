package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func planOver(t *testing.T, rules string, fixture string) error {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "0.51.0", Scratch: "{scratch}", Have: []wire.Result{},
			Config: []wire.Config{{Path: rulesFile, Data: &wire.Bytes{Data: []byte(rules)}}}},
		For: wire.ForRun, Target: "source", Fixtures: []string{fixture},
	})
	return err
}

// TestAFixtureNoRuleReadsIsRefused: ast-grep passes over a named file of a language no rule has, with no word, and the
// run would read as clean.
func TestAFixtureNoRuleReadsIsRefused(t *testing.T) {
	const js = "id: a\nlanguage: JavaScript\n"
	const two = js + "---\nid: b\nlanguage: py\n"
	for _, tc := range []struct {
		rules, fixture string
		read           bool
	}{
		{js, "bad/a.js", true},
		{js, "a.mjs", true},
		{js, "a.jsx", true},
		{js, ".hidden.js", true},
		{js, "page.html", true}, // the scripts of an HTML file are read by JavaScript rules
		{two, "a.pyi", true},
		{"id: a\nlanguage: TS\n", "a.mts", true},
		{"id: a\nlanguage: TypeScript\n", "a.tsx", false},
		{js, "a.py", false},
		{js, "a.ts", false},
		{js, "notes.txt", false},
		{js, "Makefile", false},
		{js, "a.JS", false},
		{js, ".js", false},
		{"id: a\nlanguage: Python\n", "page.html", false},
		{"", "a.js", false},
	} {
		err := planOver(t, tc.rules, tc.fixture)
		if tc.read && err != nil {
			t.Errorf("%q over %s: refused: %v", tc.rules, tc.fixture, err)
		}
		if !tc.read && (err == nil || !strings.Contains(err.Error(), "no rule reads this file's language: "+tc.fixture)) {
			t.Errorf("%q over %s: not refused by name: %v", tc.rules, tc.fixture, err)
		}
	}
}

// TestExitOneWithNoErrorMatchDidNotRun: ast-grep exits 1 when a rule of severity error matched, so a list with no such
// match is not the report of that run.
func TestExitOneWithNoErrorMatchDidNotRun(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	match := func(severity string) string {
		return `[{"ruleId":"a","message":"m","file":"a.js","severity":"` + severity + `"}]`
	}
	for _, tc := range []struct {
		exit   int
		stdout string
		ran    bool
	}{
		{0, "[]", true},
		{0, match("warning"), true},
		{1, match("error"), true},
		{1, "[]", false},
		{1, match("warning"), false},
	} {
		exit, cut := tc.exit, false
		resp, err := p.Findings(wire.FindingsRequest{
			Gathered: wire.Gathered{ToolVersion: "0.51.0", Scratch: "/s",
				Config: []wire.Config{{Path: rulesFile, Data: &wire.Bytes{Data: []byte("id: a\nlanguage: JavaScript\n")}}},
				Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Cut: &cut, Files: []wire.File{},
					Stdout: &wire.Bytes{Data: []byte(tc.stdout)}, Stderr: &wire.Bytes{Data: []byte{}}}}},
			Fixtures: []string{"a.js"},
		})
		if err != nil {
			t.Fatalf("exit %d, %s: %v", tc.exit, tc.stdout, err)
		}
		if resp.Ran != tc.ran || (!tc.ran && (resp.Why == "" || resp.Findings == nil || len(resp.Findings) != 0)) {
			t.Errorf("exit %d, %s: ran %v, why %q, %d findings", tc.exit, tc.stdout, resp.Ran, resp.Why, len(resp.Findings))
		}
	}
}

// TestAConfigSentWithoutItsBytesIsRefused: the engine sends a config file of more than 1 MiB without them, and no
// check of its text could then be made.
func TestAConfigSentWithoutItsBytesIsRefused(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, use := range []wire.For{wire.ForRun} {
		_, err = p.Plan(wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "0.51.0", Scratch: "{scratch}", Have: []wire.Result{}, Config: []wire.Config{{Path: rulesFile}}},
			For:      use, Target: "source", Fixtures: []string{"a.py"},
		})
		if err == nil || !strings.Contains(err.Error(), "rules.yml was sent without its bytes") {
			t.Errorf("for %s: got %v, want a refusal that names the missing bytes", use, err)
		}
	}
}

// TestARunTakesNoMoreThanOneConfig: the plan runs the first config, so the checks must have read no other. A proof run
// may have none to give, and there is then nothing to run.
func TestARunTakesNoMoreThanOneConfig(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	one := wire.Config{Path: rulesFile, Data: &wire.Bytes{Data: []byte("id: a\nlanguage: JavaScript\n")}}
	plan := func(configs ...wire.Config) (wire.PlanResponse, error) {
		return p.Plan(wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "0.51.0", Scratch: "{scratch}", Have: []wire.Result{}, Config: configs},
			For:      wire.ForRun, Target: "source", Fixtures: []string{"a.js"},
		})
	}
	if resp, err := plan(); err != nil || len(resp.Steps) != 0 {
		t.Errorf("no config: got %d steps, %v, want none", len(resp.Steps), err)
	}
	if _, err := plan(one, one); err == nil || !strings.Contains(err.Error(), "a run takes one rules.yml") {
		t.Errorf("two configs: got %v, want a refusal that says a run takes one", err)
	}
}
