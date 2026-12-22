package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func runPlan(t *testing.T, fixtures ...string) (wire.PlanResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "0.51.0", Scratch: "{scratch}", Have: []wire.Result{},
			Config: []wire.Config{{Path: rulesFile, Data: &wire.Bytes{Data: []byte("id: a\nlanguage: JavaScript\n")}}}},
		For: wire.ForRun, Target: "source", Fixtures: fixtures,
	})
}

// TestARunNamesItsOwnProjectConfig: the run places an sgconfig.yml of its own and names it, so one from a folder above
// the scratch folder is never searched for.
func TestARunNamesItsOwnProjectConfig(t *testing.T) {
	resp, err := runPlan(t, "bad/a.js")
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Steps) != 1 || resp.Steps[0].Run == nil {
		t.Fatalf("steps %+v", resp.Steps)
	}
	run := resp.Steps[0].Run
	want := []string{"scan", "--config", "{scratch}/sgconfig.yml", "--json=compact", "--rule", "{scratch}/rules.yml", "{scratch}/bad/a.js"}
	if !reflect.DeepEqual(run.Argv, want) {
		t.Errorf("argv %q, want %q", run.Argv, want)
	}
	if len(run.Place) != 1 || run.Place[0].Path != "sgconfig.yml" || string(run.Place[0].Data.Data) != "ruleDirs: []\n" {
		t.Errorf("placed %+v", run.Place)
	}
}

// TestAFixtureNamedAsTheProjectConfigIsRefused: it would take the place of the file the run names.
func TestAFixtureNamedAsTheProjectConfigIsRefused(t *testing.T) {
	for _, name := range []string{"sgconfig.yml", "./sgconfig.yml", "a/sgconfig.yml", "SGConfig.yml"} {
		if _, err := runPlan(t, "bad/a.js", name); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: not refused by name: %v", name, err)
		}
	}
}
