package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTheBookHoldsNoPresetByHandForTheToolUnderTest(t *testing.T) {
	t.Parallel()
	row := func(tool, byHand string) string {
		return `{"hand_written_presets":` + byHand + `,"tool_id":"` + tool + `"}` + "\n"
	}
	root := tree(t, map[string]string{
		"rulebook/rules.jsonl": `{"rule_id":"a.b.1","status":"draft"}` + "\n",
		"rulebook/tools.jsonl": row("a-tool", "true") + row("other", "true"),
	})
	if err := holdBook(root, "a.b.1", "a-tool"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "rulebook", "tools.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if want := row("a-tool", "false") + row("other", "true"); string(got) != want {
		t.Errorf("tools.jsonl:\n%swant:\n%s", got, want)
	}
	if err := holdBook(root, "a.b.1", "absent"); err == nil {
		t.Error("a tool with no row was taken")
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

func TestAPairIsPlantedOnlyWhereTheBindingHasNone(t *testing.T) {
	t.Parallel()
	root := tree(t, map[string]string{
		"rulebook/bindings.jsonl":      `{"n":1,"rule_id":"a.b.1","tool_id":"a-tool"}` + "\n",
		"rulebook/example_pairs.jsonl": "",
	})
	s := sample{rule: "a.b.1", pairPath: "src/x.js", pair: map[string]string{"bad.js": "bad", "good.js": "good"}}
	if err := plantPair(root, "a-tool", s); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "rulebook", "bindings.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"n":1,"pair":1,"pair_path":"src/x.js","rule_id":"a.b.1","tool_id":"a-tool"}` + "\n"; string(got) != want {
		t.Errorf("bindings.jsonl:\n%swant:\n%s", got, want)
	}
	if err := plantPair(root, "a-tool", s); err == nil {
		t.Error("a binding with a pair was planted again")
	}
}
