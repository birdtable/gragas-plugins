package main

import (
	"errors"
	"testing"
)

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

func TestTheControlIsRedForScriptAtAlone(t *testing.T) {
	t.Parallel()
	red := errors.New("prove: not proven")
	gone := []cell{{Result: "not run", Reason: "tool missing"}}
	words := outcome{said: "the package holds nothing at its script_at"}
	for name, c := range map[string]struct {
		line bool
		o    outcome
		err  error
		want bool
	}{
		"the words, no line":                 {false, words, red, true},
		"the words, the line":                {true, words, red, true},
		"a missing tool":                     {false, outcome{cells: gone}, red, true},
		"missing under a line":               {true, outcome{cells: gone}, red, false},
		"another reason":                     {false, outcome{cells: []cell{{Result: "not run", Reason: "sandbox missing"}}}, red, false},
		"one cell failed":                    {false, outcome{cells: append([]cell{{Result: "fail"}}, gone...)}, red, false},
		"a screen that only shows script_at": {false, outcome{said: "  script_at /bin/x"}, errors.New("plugin approve showed no digest to approve: script_at /bin/x"), false},
		"a failed install":                   {false, outcome{}, errors.New("npm ci: exit status 1"), false},
		"proven":                             {false, words, nil, false},
	} {
		if got := controlRed(c.line, c.o, c.err); (got == nil) != c.want {
			t.Errorf("%s: %v, want OK %v", name, got, c.want)
		}
	}
}
