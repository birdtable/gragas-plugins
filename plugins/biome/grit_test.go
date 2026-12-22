package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const gritRoot = `{"plugins":["./rules/x.grit"]}`

func gritPlan(t *testing.T, config []wire.Config, round int, fixture string, have ...wire.Result) (wire.PlanResponse, error) {
	t.Helper()
	return Biome{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "source", Round: round, Fixtures: []string{fixture}})
}

// TestGritIsReadAndPlaced holds that a .grit the root config names is read before the run and placed for it.
func TestGritIsReadAndPlaced(t *testing.T) {
	first, err := gritPlan(t, conf("biome.json", gritRoot), 0, sheet)
	if err != nil || first.Final || len(first.Steps) != 1 || first.Steps[0].Read == nil || first.Steps[0].Read.Glob != "rules/x.grit" {
		t.Fatalf("round 0: %+v, %v", first, err)
	}
	second, err := gritPlan(t, conf("biome.json", gritRoot), 1, sheet, read("rules/x.grit", "`a`"))
	if err != nil || !second.Final || len(second.Steps) != 1 || second.Steps[0].Run == nil {
		t.Fatalf("round 1: %+v, %v", second, err)
	}
	placed := second.Steps[0].Run.Place
	if !slices.ContainsFunc(placed, func(f wire.File) bool { return f.Path == "rules/x.grit" }) {
		t.Errorf("the .grit is not placed: %+v", placed)
	}
	if _, err := gritPlan(t, conf("biome.json", gritRoot), 1, sheet, read("rules/x.grit", "")); err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Errorf("a .grit that is not there: %v", err)
	}
}

// TestGritNamedTwice holds that two spellings of one file are one read and one placed file.
func TestGritNamedTwice(t *testing.T) {
	config := conf("biome.json", `{"plugins":["x.grit","./x.grit"]}`)
	first, err := gritPlan(t, config, 0, sheet)
	if err != nil || len(first.Steps) != 1 {
		t.Fatalf("round 0: %+v, %v", first, err)
	}
	second, err := gritPlan(t, config, 1, sheet, read("x.grit", "`a`"))
	if err != nil || len(second.Steps) != 1 || second.Steps[0].Run == nil || len(second.Steps[0].Run.Place) != 1 {
		t.Fatalf("round 1: %+v, %v", second, err)
	}
}

// TestGritRefused holds the plugin entries the plan does not take.
func TestGritRefused(t *testing.T) {
	for name, entry := range map[string]string{
		"an object": `{"path":"./x.grit"}`, "null": `null`, "a script": `"./x.js"`, "a folder or package": `"some-rules"`,
		"an absolute path": `"/etc/x.grit"`, "a way up": `"../x.grit"`, "a way up inside": `"a/../../x.grit"`,
		"a glob": `"./*.grit"`, "a brace": `"./{a,b}.grit"`, "a backslash": `"a\\x.grit"`, "capitals": `"./x.GRIT"`,
	} {
		got, err := gritPlan(t, conf("biome.json", `{"plugins":[`+entry+`]}`), 0, sheet)
		if err == nil || !strings.Contains(err.Error(), "plugin") {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	config := conf("biome.json", `{"extends":["./shared/base.json"]}`)
	if _, err := gritPlan(t, config, 1, sheet, read("shared/base.json", `{"plugins":["./x.grit"]}`)); err == nil || !strings.Contains(err.Error(), "root config") {
		t.Errorf("a plugin of an extended file: %v", err)
	}
	// The fixture has the .grit's path in other letters: one file where case folds.
	if _, err := gritPlan(t, conf("biome.json", `{"plugins":["./A.ts/x.grit"]}`), 1, "a.ts/x.grit", read("A.ts/x.grit", "`a`")); err == nil || !strings.Contains(err.Error(), "run's own") {
		t.Errorf("a fixture at the .grit's path: %v", err)
	}
}

// TestGritFindingIsNoRules holds that a .grit's finding is keyed by Biome's category, whatever its message names.
func TestGritFindingIsNoRules(t *testing.T) {
	const report = `{"summary":{"unchanged":1},"diagnostics":[{"severity":"error","message":"lint/suspicious/noConsole","category":"plugin","location":{"path":"a.ts","start":{"line":1,"column":1}}}]}`
	got, err := Biome{}.Findings(wire.FindingsRequest{Gathered: gathered(conf("biome.json", gritRoot), read("rules/x.grit", "`a`"), ran(1, report, "")), Fixtures: []string{sheet}})
	if err != nil || !got.Ran || len(got.Findings) != 1 || got.Findings[0].Key != "plugin" {
		t.Errorf("%+v, %v", got, err)
	}
}
