package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheBookHoldsNoPresetByHandForTheToolUnderTest(t *testing.T) {
	t.Parallel()
	row := func(tool, byHand string) string {
		return `{"hand_written_presets":` + byHand + `,"tool_id":"` + tool + `"}` + "\n"
	}
	root := tree(t, map[string]string{
		"rulebook/base/a/rules/b.jsonl": `{"id":"a.b.1","status":"draft"}` + "\n",
		"rulebook/tools.jsonl":          row("a-tool", "true") + row("other", "true"),
	})
	if err := holdBook(root, "a.b.1", "a-tool"); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"rulebook/tools.jsonl":          row("a-tool", "false") + row("other", "true"),
		"rulebook/base/a/rules/b.jsonl": `{"id":"a.b.1","status":"active"}` + "\n",
	} {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s:\n%swant:\n%s", path, got, want)
		}
	}
	if err := holdBook(root, "a.b.1", "absent"); err == nil {
		t.Error("a tool with no row was taken")
	}
	if err := holdBook(root, "a.b.2", "a-tool"); err == nil {
		t.Error("a rule the book does not hold was taken")
	}
}

func TestOnlyACellThatPassedIsProven(t *testing.T) {
	t.Parallel()
	pass := `{"tool":"t","binding":"a.b.1#1","result":"pass"}`
	for name, c := range map[string]struct {
		cells string
		want  bool
	}{
		"a passed cell":             {pass, true},
		"a cell that did not run":   {`{"tool":"t","binding":"a.b.1#1","result":"not run","reason":"no tool"}`, false},
		"one of two red":            {pass + `,{"tool":"t","binding":"a.b.1#2","result":"fail"}`, false},
		"no cell":                   {"", false},
		"another tool's cell alone": {`{"tool":"u","binding":"a.b.1#1","result":"pass"}`, false},
		"another rule's cell alone": {`{"tool":"t","binding":"a.b.10#1","result":"pass"}`, false},
	} {
		if _, err := judge([]byte(`{"cells":[`+c.cells+`]}`), "t", "a.b.1"); (err == nil) != c.want {
			t.Errorf("%s: %v, want proven %v", name, err, c.want)
		}
	}
}

func TestTheControlIsRedForTheMissingLineAlone(t *testing.T) {
	t.Parallel()
	red := errors.New("prove: not proven")
	gone := []cell{{Result: "not run", Reason: "tool missing"}}
	said := "tried grant x (it is there, and a pinned find takes no program below the project: name one outside it)"
	for name, c := range map[string]struct {
		o    outcome
		err  error
		want bool
	}{
		"the words":        {outcome{said: said}, red, true},
		"the words, cells": {outcome{said: said, cells: gone}, red, true},
		"a missing tool":   {outcome{cells: gone}, red, false},
		"one cell failed":  {outcome{said: said, cells: append([]cell{{Result: "fail"}}, gone...)}, red, false},
		"a failed install": {outcome{}, errors.New("npm ci: exit status 1"), false},
		"proven":           {outcome{said: said}, nil, false},
	} {
		if got := controlRed(c.o, c.err); (got == nil) != c.want {
			t.Errorf("%s: %v, want OK %v", name, got, c.want)
		}
	}
}

func TestTheReportHoldsThePassUnderTheEntry(t *testing.T) {
	t.Parallel()
	cellOf := func(rule, entry, result string) string {
		return "record: gragas prove\n{\n \"data\": {\"cells\": [{\"rule\": \"" + rule + "\", \"entry\": \"" + entry + "\", \"result\": \"" + result + "\"}]}\n}\nafter"
	}
	for name, c := range map[string]struct {
		said string
		want bool
	}{
		"passed":        {cellOf("a.b.1", "t source: e", "pass"), true},
		"failed":        {cellOf("a.b.1", "t source: e", "fail"), false},
		"another entry": {cellOf("a.b.1", "t source: f", "pass"), false},
		"another rule":  {cellOf("a.b.2", "t source: e", "pass"), false},
		"no report":     {"not ready", false},
	} {
		if err := reported(c.said, "t", sample{rule: "a.b.1", entry: "e"}); (err == nil) != c.want {
			t.Errorf("%s: %v, want held %v", name, err, c.want)
		}
	}
}

func TestASampleStandsInForRecordJSONOnlyWhereItNamesATool(t *testing.T) {
	t.Parallel()
	root := tree(t, nil)
	c, locked, err := callsOf(root, "plugins/absent/1.0.0", sample{tool: "a-tool", version: "1.2.3"})
	if err != nil || c.Tool != "a-tool" || c.Version != "1.2.3" || locked != "node_modules/a-tool" {
		t.Errorf("a named tool: %+v %q %v", c, locked, err)
	}
	if _, _, err := callsOf(root, "plugins/absent/1.0.0", sample{}); err == nil {
		t.Error("a bundle with no record.json was taken for a sample that names no tool")
	}
}

func TestNarrowKeepsTheSampleRulesPairAlone(t *testing.T) {
	t.Parallel()
	bound := func(id, tool, pair string) string {
		return `{"id":"` + id + `","bindings":[{"tool":"` + tool + `","entry":"e"` + pair + `,"options":{"max":1}}]}`
	}
	pair := `,"pair":1,"pair_path":"a.go"`
	rows := []string{bound("x.y.1", "lint", pair), bound("x.y.10", "lint", pair), bound("x.y.2", "other", pair)}
	root := tree(t, map[string]string{"rulebook/x/y/rules/z.jsonl": strings.Join(rows, "\n")})
	if err := narrow(root, "lint", "x.y.1"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "rulebook", "x", "y", "rules", "z.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Join([]string{rows[0], bound("x.y.10", "lint", ""), rows[2]}, "\n"); string(got) != want {
		t.Errorf("narrow left\n%s\nwant\n%s", got, want)
	}
}

func TestTheManifestsOwnInstallIsRun(t *testing.T) {
	install := func(words ...any) map[string]any { return map[string]any{"wiring": map[string]any{"install": words}} }
	got := ownInstall(install("npm", "install", "--save-dev", "a@1.0.0", "b@2.0.0"))
	want := []string{"install", "--save-dev", "a@1.0.0", "b@2.0.0", "--ignore-scripts", "--no-audit", "--no-fund", "--registry=" + registry}
	if !slices.Equal(got, want) {
		t.Errorf("ownInstall = %q, want %q", got, want)
	}
	for _, m := range []map[string]any{{}, install("go", "install", "x@v1"), install("cargo", "install", "x")} {
		if got := ownInstall(m); got != nil {
			t.Errorf("ownInstall(%v) = %q, want none", m, got)
		}
	}
}

func TestALevelTheRunnerCannotGiveIsSaidSo(t *testing.T) {
	_, err := judge([]byte(`{"cells":[{"tool":"t","binding":"a.b.1#1","result":"not run","reason":"sandbox missing"}]}`), "t", "a.b.1")
	if err == nil || !strings.Contains(err.Error(), "could not set its network block") {
		t.Errorf("judge = %v, want the runner's own words", err)
	}
}
