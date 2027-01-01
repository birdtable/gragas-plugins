package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A trial, never merged: it writes the rulesets the build gives for real Spectral to read.
func TestTrialWritesTheRulesets(t *testing.T) {
	out := os.Getenv("TRIAL_OUT")
	if out == "" {
		t.Skip("no TRIAL_OUT")
	}
	const def = `{"given":"$.components.schemas.*.properties.*~","then":{"function":"casing"}}`
	for name, c := range map[string]struct{ options, own string }{
		"camel":     {`{"type":"camel"}`, ""},
		"snake":     {`{"type":"snake"}`, ""},
		"own-snake": {`{"type":"camel"}`, "rules:\n  path-casing:\n    then:\n      functionOptions:\n        type: snake\n"},
	} {
		req := wire.BuildRequest{Packages: []wire.BuildPackage{cased("", def, c.options)}}
		if c.own != "" {
			req.Own = []wire.File{ownLinesOf(c.own)}
		}
		res, err := (Spectral{}).Build(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(out, name+".yaml"), []byte(res.Files[0].Text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
