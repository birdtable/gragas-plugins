package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A trial, never merged: it writes the built files of each example policy for the real runners and Conftest.
func TestTrialWritesTheReportPolicies(t *testing.T) {
	out := os.Getenv("TRIAL_OUT")
	if out == "" {
		t.Skip("no TRIAL_OUT")
	}
	for name, c := range map[string]struct {
		report, files string
		today         bool
	}{
		"tests_go":         {report: "go", files: "**/package.json"},
		"tests_vitest":     {report: "vitest", files: "**/package.json"},
		"tests_playwright": {report: "playwright", files: "**/package.json"},
		"tests_node":       {report: "node", files: "**/package.json"},
		"links_lychee":     {report: "lychee", files: "**/package.json"},
		"exemption_dates":  {today: true, files: "exemptions.json"},
	} {
		rego, err := os.ReadFile("testdata/reports/" + name + ".rego")
		if err != nil {
			t.Fatal(err)
		}
		options := map[string]any{"rego": string(rego)}
		if c.report != "" {
			options["report"] = c.report
		}
		if c.today {
			options["today"] = true
		}
		e := ruled(name, options, "r")
		e.Files = []string{c.files}
		res, err := buildOf(wire.BuildRequest{}, e)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(out, name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range res.Files {
			if err := os.WriteFile(filepath.Join(dir, f.Path), []byte(f.Text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}
