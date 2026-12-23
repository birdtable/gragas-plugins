package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestPrinted: the check takes the printed config, and no run where the config cannot be printed whole.
func TestPrinted(t *testing.T) {
	printing := ran(0, `{"extends":["./gragas-print.mjs"],"rules":{"void-style":2}}`, unprintable+"elements.1.my-el.flow\n")
	_, err := HTMLValidate{}.Plan(wire.PlanRequest{Gathered: gathered(conf(".htmlvalidate.mjs", "export default {}"), printing), For: wire.ForRun, Target: "source", Round: 1, Fixtures: []string{page}})
	if err == nil || !strings.Contains(err.Error(), "elements.1.my-el.flow") {
		t.Errorf("a function in the config: %v", err)
	}
	whole := ran(0, `{"extends":["./x"],"rules":{}}`, "")
	file, err := reprinted(&whole, "/scratch")
	if err != nil || file.Data.Text() != `{"root":true,"rules":{"no-unused-disable":"off"}}` {
		t.Errorf("the config the check takes: %q, %v", file.Data.Text(), err)
	}
}

// TestGrouped: one file a step, and never more steps than a plan may give.
func TestGrouped(t *testing.T) {
	for _, n := range []int{1, 15, 16, 400} {
		var fixtures []string
		for i := range n {
			fixtures = append(fixtures, fmt.Sprintf("%d.html", i))
		}
		steps := checks(printedName, fixtures, nil)
		if len(steps) != min(n, mostDumps)+1 {
			t.Errorf("%d fixtures give %d steps", n, len(steps))
		}
		var all []string
		for _, group := range grouped(fixtures) {
			all = append(all, group...)
		}
		if strings.Join(all, " ") != strings.Join(fixtures, " ") {
			t.Errorf("%d fixtures are not all dumped", n)
		}
	}
}

// TestDumps: a file that was not read, a list that is not whole and a step that is missing end the check as not run.
func TestDumps(t *testing.T) {
	cut := true
	short := ran(0, dumpPage, "")
	short.Cut = &cut
	for want, dumps := range map[string][]wire.Result{
		"did not read a.html":   {ran(0, "", "")},
		"cut short":             {short},
		"files' tokens: exit 1": {ran(1, "", "boom")},
		"not in a fixture":      {ran(0, strings.ReplaceAll(dumpPage, "a.html", "b.html"), "")},
		"not every step":        {},
	} {
		have := append([]wire.Result{ran(0, printdd, "")}, dumps...)
		have = append(have, ran(0, "[]", ""))
		got, err := HTMLValidate{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), have...), Fixtures: []string{page}})
		if err != nil || got.Ran || !strings.Contains(got.Why, want) {
			t.Errorf("%s: ran %v, why %q, %v", want, got.Ran, got.Why, err)
		}
	}
}

// TestUnusedDisable: html-validate crashes on a disable comment where no-unused-disable is not loaded, so the config the
// check takes has it, off unless the config names it itself.
func TestUnusedDisable(t *testing.T) {
	for printed, want := range map[string]string{
		`{"rules":{}}`: `"no-unused-disable":"off"`,
		`{"rules":{"no-unused-disable":"error"}}`: `"no-unused-disable":"error"`,
	} {
		print := ran(0, printed, "")
		file, err := reprinted(&print, "/scratch")
		if err != nil || !strings.Contains(file.Data.Text(), want) {
			t.Errorf("%s: %q, %v", printed, file.Data.Text(), err)
		}
	}
}

// TestRefusalAsRecorded: the refusal reads as the recorded run of a config with six shapes printed it.
func TestRefusalAsRecorded(t *testing.T) {
	const line = "the config cannot be checked as printed, at extends.0.elements.0.my-el.flow, extends.1.extends (it is no list), extends.2.extends.0 (it is not a text), extends.3.plugins (it loads plugins), extends.4 (html-validate:made-up is no preset of html-validate), extends.5 (no-such-config cannot be loaded): give each named member as a value JSON holds, take out plugins and transform, and name configs that load, to run the check"
	members := "extends.0.elements.0.my-el.flow, extends.1.extends (it is no list), extends.2.extends.0 (it is not a text), extends.3.plugins (it loads plugins), extends.4 (html-validate:made-up is no preset of html-validate), extends.5 (no-such-config cannot be loaded)"
	print := ran(0, `{"rules":{}}`, unprintable+members+"\n")
	if _, err := reprinted(&print, "/scratch"); err == nil || !strings.Contains(err.Error(), line+" (at /config/0/data)") {
		t.Errorf("got %v, want %q", err, line)
	}
}
