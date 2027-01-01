package main

import (
	"flag"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

// TestCases holds testdata/cases to what this package answers, so gragas plugin test judges the same.
func TestCases(t *testing.T) {
	placed := conf(script(warnings))
	gathered := func(config []wire.Config, have ...wire.Result) wire.Gathered {
		return wire.Gathered{ToolVersion: "0.12.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
	}
	ran := func(exit int, stdout string) wire.Result {
		return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}}
	}
	findingsOf := func(run wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(placed, run), Fixtures: []string{"publish"}}
	}
	request := wire.BuildRequest{ToolVersion: "0.12.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry(severityKey, `"warning"`, wire.SeverityError, "supply.workflows.4")}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/shellcheck"}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"plan", wire.PlanRequest{Gathered: gathered(placed), For: wire.ForRun, Target: target, Fixtures: []string{"publish"}}},
		{"findings", findingsOf(ran(1, `{"comments":[{"file":"/scratch/publish","line":2,"column":1,"level":"warning","code":2164,"message":"Use cd ... || exit."}]}`))},
		{"findings", findingsOf(ran(2, `{"comments":[]}`))},
		{"entries", wire.EntriesRequest{Gathered: gathered(placed), Target: target}},
		{"build", request},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
