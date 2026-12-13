package main

import (
	"os"
	"strings"
	"testing"
)

// TestAstGrepAnswers holds what the 2.0.0 manifest answers for ast-grep under contract 2: the install line and the
// suppression comment. The two ruleDirs answers (by package manifest, and placed) are one choice by the project's
// files, which contract 2 cannot say; they wait for contract 3. Risk: an answer that drifts from the line printed.
func TestAstGrepAnswers(t *testing.T) {
	data, err := os.ReadFile("2.0.0/plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nextends: false\n",
		"\nwiring:\n  install:\n    - npm\n    - i\n    - \"@ast-grep/cli@0.51.0\"\n    - -g\n",
		"\nwaive:\n  comment: \"// ast-grep-ignore: {entry}, gragas-waiver-{waiver}\"\n",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plugin.yaml does not hold %q", want)
		}
	}
}
