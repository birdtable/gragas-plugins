package main

// On the trial branch alone: the built files of the two newest report words.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestTrialWritesWords(t *testing.T) {
	out := os.Getenv("WORDS_OUT")
	if out == "" {
		t.Skip("no WORDS_OUT")
	}
	for name, report := range map[string]string{"modules_dependency_cruiser": "dependency-cruiser", "files_agnix": "agnix"} {
		e := ruled(name, map[string]any{"rego": read1(t, "testdata/reports/"+name+".rego"), "report": report}, "r")
		e.Files = []string{"**/package.json"}
		res, err := buildOf(wire.BuildRequest{}, e)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range res.Files {
			put(t, filepath.Join(out, name, f.Path), f.Text)
		}
	}
}
