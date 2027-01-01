package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A trial, never merged: it writes the built files of a licence policy for real pnpm and Conftest.
func TestTrialWritesTheLicencePolicy(t *testing.T) {
	out := os.Getenv("TRIAL_OUT")
	if out == "" {
		t.Skip("no TRIAL_OUT")
	}
	rego, err := os.ReadFile("../../trial/licences/licences.rego")
	if err != nil {
		t.Fatal(err)
	}
	e := ruled("licences", map[string]string{"rego": string(rego), "list": pnpmLicences}, "r")
	e.Files = []string{"**/package.json"}
	res, err := buildOf(wire.BuildRequest{}, e)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if err := os.WriteFile(filepath.Join(out, f.Path), []byte(f.Text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
