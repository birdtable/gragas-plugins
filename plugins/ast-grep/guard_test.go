package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const plainRule = "{\"id\":\"a\",\"language\":\"JavaScript\",\"rule\":{\"pattern\":\"a\"}}\n"

func planFor(t *testing.T, use wire.For, text string, fixtures ...string) (wire.PlanResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{{Path: rulesFile, Data: &wire.Bytes{Data: []byte(text)}}}},
		For:      use, Target: "source", Fixtures: fixtures,
	})
}

// ast-grep loads a native library for each language customLanguages names, so a config that holds the key is refused,
// in any document and by any way YAML writes it at the top of one.
func TestCustomLanguagesAreRefused(t *testing.T) {
	for _, text := range []string{
		"customLanguages: {x: {libraryPath: x.so}}\n",
		plainRule + "---\ncustomLanguages: {}\n",
		"\"custom\\x4Canguages\": {}\n",
		"a: &a {customLanguages: {}}\n<<: *a\n",
	} {
		for _, use := range []wire.For{wire.ForConfig, wire.ForRun} {
			if _, err := planFor(t, use, text, "a.js"); err == nil || !strings.Contains(err.Error(), "customLanguages") {
				t.Errorf("for %s, %q: got %v, want a refusal that names customLanguages", use, text, err)
			}
		}
	}
}

// An sgconfig.yml beside the run would be read by ast-grep, custom languages and all, so no run is planned with one.
func TestAProjectConfigBesideTheRunIsRefused(t *testing.T) {
	for _, f := range []string{"sgconfig.yml", "sgconfig.yaml", "a/SGConfig.YML"} {
		if _, err := planFor(t, wire.ForRun, plainRule, "a.js", f); err == nil || !strings.Contains(err.Error(), "sgconfig") {
			t.Errorf("fixture %q: got %v, want a refusal that names sgconfig", f, err)
		}
	}
	if _, err := planFor(t, wire.ForRun, plainRule, "a.js", "my-sgconfig.yml"); err != nil {
		t.Errorf("a fixture ast-grep does not read as its config was refused: %v", err)
	}
}

// ast-grep loads a custom language's library only when the command line allows it: no command line of the plugin does.
func TestNoCommandLineAllowsCustomLanguages(t *testing.T) {
	resp, err := planFor(t, wire.ForRun, plainRule, "a.js")
	if err != nil {
		t.Fatal(err)
	}
	runs := 0
	for _, s := range resp.Steps {
		if s.Run == nil {
			continue
		}
		runs++
		if slices.ContainsFunc(s.Run.Argv, func(a string) bool { return strings.HasPrefix(a, "--custom-languages") }) {
			t.Errorf("the run's command line allows custom languages: %q", s.Run.Argv)
		}
	}
	if runs == 0 {
		t.Fatal("the plan holds no run")
	}
	if strings.Contains(string(adapter), "--custom-languages") {
		t.Error("adapter.yaml names --custom-languages")
	}
}
