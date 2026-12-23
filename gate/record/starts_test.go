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
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"the cell's reason": {errors.New("prove: not proven: the package holds nothing at its script_at"), true},
		"a refused approve": {errors.New("plugin approve refused: nothing at script_at"), true},
		"proven":            {nil, false},
		"a failed install":  {errors.New("npm ci: exit status 1"), false},
	} {
		if got := redForScriptAt(c.err); (got == nil) != c.want {
			t.Errorf("%s: %v, want OK %v", name, got, c.want)
		}
	}
}
