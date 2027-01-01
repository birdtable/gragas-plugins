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
	const builtText = `{"rules":{"supply.bumps.1":{"level":"error"}}}`
	placed := conf(builtText)
	gathered := func(config []wire.Config, have ...wire.Result) wire.Gathered {
		return wire.Gathered{ToolVersion: "14.2.2", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
	}
	read := wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: "package.json", Data: wire.Bytes{Data: []byte(
		`{"dependencies":{"a":"1.0.0","b":"1.0.0"}}` + "\n---\n" + `{"dependencies":{"a":"1.1.0","b":"1.1.0"}}` + "\n")}}}}
	ran := func(exit int, stdout string) wire.Result {
		return wire.Result{Round: 1, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}}
	}
	plan := func(round int, have ...wire.Result) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(placed, have...), For: wire.ForRun, Target: target, Round: round, Fixtures: []string{"package.json"}}
	}
	findingsOf := func(run wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(placed, run), Fixtures: []string{"package.json"}}
	}
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "supply.bumps.1", Target: target, Severity: wire.SeverityError, Rules: []string{"supply.bumps.1"}}, Files: []string{}, Exempt: []string{}}
	build := wire.BuildRequest{ToolVersion: "14.2.2", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/danger"}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"plan", plan(0)},
		{"plan", plan(1, read)},
		{"findings", findingsOf(ran(1, `{"fails":[{"message":"supply.bumps.1: two bumps","file":"package.json","line":1}],"warnings":[]}`))},
		{"findings", findingsOf(ran(0, ""))},
		{"entries", wire.EntriesRequest{Gathered: gathered(placed), Target: target}},
		{"build", build},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
