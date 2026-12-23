package main

import (
	"errors"
	"testing"
)

func TestOnlyAStartedToolIsProven(t *testing.T) {
	t.Parallel()
	s := sample{key: "k", bad: "bad.css", good: "good.css"}
	hit := `{"msg":"x (t k)","path":"bad.css"}`
	for name, c := range map[string]struct {
		doc  string
		want bool
	}{
		"a finding in the bad file":  {`{"findings":[` + hit + `],"not_checked":[]}`, true},
		"not checked":                {`{"findings":[` + hit + `],"not_checked":[{"tool":"t","msg":"no tool"}]}`, false},
		"an empty answer":            {`{"findings":[],"not_checked":[]}`, false},
		"a finding in the good file": {`{"findings":[` + hit + `,{"path":"good.css"}],"not_checked":[]}`, false},
	} {
		a, err := parseCheck([]byte(c.doc))
		if err != nil {
			t.Fatal(err)
		}
		if err := proven("t", s, a); (err == nil) != c.want {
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
		"the control's own reason": {errors.New("not checked: the package holds nothing at its script_at"), true},
		"proven":                   {nil, false},
		"a refused approve":        {errors.New("plugin approve showed no digest to approve: script_at /bin/x"), false},
		"a failed install":         {errors.New("npm ci: exit status 1"), false},
	} {
		if got := redForScriptAt(c.err); (got == nil) != c.want {
			t.Errorf("%s: %v, want OK %v", name, got, c.want)
		}
	}
}
