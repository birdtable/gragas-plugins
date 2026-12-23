package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestExtendedOverrides: an object under `extends` with overrides of its own, at any depth, ends the run as not run.
func TestExtendedOverrides(t *testing.T) {
	for member, config := range map[string][]wire.Config{
		"extends.overrides":           conf(".stylelintrc.json", `{"extends":{"overrides":[{"files":["*.scss"],"rules":{"color-no-hex":true}}]},"rules":{}}`),
		"extends.0.extends.overrides": conf(".stylelintrc.yaml", "extends:\n  - extends:\n      overrides: []\nrules: {}\n"),
	} {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", ""), ran(0, "", control, "")), Fixtures: []string{sheet}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ran || !strings.Contains(got.Why, member) {
			t.Errorf("%s: ran %v, %q", member, got.Ran, got.Why)
		}
	}
}

// TestPackagePrints: a config that names a package under `extends` is printed for each fixture too, and a print that
// differs from the probe's ends the run as not run, naming the file.
func TestPackagePrints(t *testing.T) {
	config := conf(".stylelintrc.json", `{"extends":"shared","rules":{}}`)
	sheets := []string{"a.css", "b.scss"}
	plain := ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")
	other := ran(0, `{"rules":{"color-no-hex":null}}`, "", "")
	plan := func(round int, fixtures []string, have ...wire.Result) wire.PlanResponse {
		got, err := Stylelint{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "source", Fixtures: fixtures, Round: round})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := plan(1, sheets, plain); got.Final || len(got.Steps) != 2 || got.Steps[1].Run.Argv[1] != "{scratch}/b.scss" {
		t.Errorf("round 1 does not print each fixture: %+v", got)
	}
	if got := plan(2, sheets, plain, plain, plain); !got.Final || len(got.Steps) != 1 {
		t.Errorf("equal prints give no run: %+v", got)
	}
	if got := plan(2, sheets, plain, plain, other); !got.Final || len(got.Steps) != 0 {
		t.Errorf("a print that differs gives a run: %+v", got)
	}
	found := func(fixtures []string, have ...wire.Result) wire.FindingsResponse {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, have...), Fixtures: fixtures})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := found(sheets, plain, plain, other); got.Ran || !strings.Contains(got.Why, "b.scss") {
		t.Errorf("a print that differs: ran %v, %q", got.Ran, got.Why)
	}
	if got := found(sheets[:1], plain, ran(0, "", control, "")); got.Ran {
		t.Error("a run with no print of the fixture reads as checked")
	}
	if got := found(sheets[:1], plain, plain, ran(0, "", control, "")); !got.Ran {
		t.Errorf("equal prints: %s", got.Why)
	}
	var many []string
	for i := range 17 {
		many = append(many, fmt.Sprintf("%d.css", i))
	}
	if got := plan(1, many, plain); !got.Final || len(got.Steps) != 0 {
		t.Errorf("17 fixtures: %+v", got)
	}
	if got := found(many, plain); got.Ran || !strings.Contains(got.Why, "16") {
		t.Errorf("17 fixtures: ran %v, %q", got.Ran, got.Why)
	}
}

// TestMarkedPrint: the wrapper's mark asks for the fixtures' prints and is not given back to Stylelint.
func TestMarkedPrint(t *testing.T) {
	config := conf("stylelint.config.mjs", "export default {};\n")
	marked := ran(0, `{"gragasPackaged":true,"rules":{}}`, "", "")
	if why := unchecked(&marked, config, "/scratch"); why != "" {
		t.Fatalf("a marked print: %q", why)
	}
	req := wire.PlanRequest{Gathered: gathered(config, marked), For: wire.ForRun, Target: "source", Fixtures: []string{sheet}, Round: 1}
	got, err := Stylelint{}.Plan(req)
	if err != nil || got.Final || len(got.Steps) != 1 || len(got.Steps[0].Run.Place) != 1 {
		t.Fatalf("round 1: %v %+v", err, got)
	}
	req.Round, req.Have = 2, append(req.Have, marked)
	got, err = Stylelint{}.Plan(req)
	if err != nil || len(got.Steps) != 1 {
		t.Fatalf("round 2: %v %+v", err, got)
	}
	if placed := string(got.Steps[0].Run.Place[0].Data.Data); strings.Contains(placed, packaged) {
		t.Errorf("the mark is placed: %s", placed)
	}
}
