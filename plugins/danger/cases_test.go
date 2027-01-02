package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	_, base, head, err := example([]wire.Result{read}, "package.json")
	if err != nil {
		t.Fatal(err)
	}
	ranAt := func(round, step, exit int, stdout string) wire.Result {
		cut := false
		return wire.Result{Round: round, Step: step, Kind: wire.KindRun, Exit: &exit, Cut: &cut, Files: []wire.File{},
			Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte{}}}
	}
	madeBy := []wire.Result{read, ranAt(gitRound, 0, 0, ""), ranAt(gitRound, 1, 0, ""), ranAt(gitRound, 2, 0, base+"\n"+head+"\n")}
	ran := func(exit int, stdout string) []wire.Result {
		return append(slices.Clone(madeBy), ranAt(dangerRound, 0, exit, stdout))
	}
	plan := func(round int, have ...wire.Result) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(placed, have...), For: wire.ForRun, Target: target, Round: round, Fixtures: []string{"package.json"}}
	}
	findingsOf := func(have []wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(placed, have...), Fixtures: []string{"package.json"}}
	}
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "supply.bumps.1", Target: target, Severity: wire.SeverityError, Rules: []string{"supply.bumps.1"}}, Files: []string{}, Exempt: []string{}}
	build := wire.BuildRequest{ToolVersion: "14.2.2", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/danger"}
	forConfig := func(text string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(conf(text)), For: wire.ForConfig, Target: target, Fixtures: []string{}}
	}
	// What Danger 14.2.2 itself printed over two bumps, on a hosted runner.
	report, err := os.ReadFile(filepath.Join(bundle, "testdata", "recordings", "14.2.2", "planted.json"))
	if err != nil {
		t.Fatal(err)
	}
	optioned := entry
	optioned.Options = []byte(`{"cooldown":7}`)
	refused := build
	refused.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{optioned}}}
	// A build's own files, by their built names, for gragas to read back.
	made, err := Danger{}.Build(build)
	if err != nil {
		t.Fatal(err)
	}
	var builtFiles []wire.Config
	// The same files as a read hands them over, which is how gragas reads a build back.
	readBack := wire.Result{Kind: wire.KindRead, Files: []wire.File{}}
	for _, f := range made.Files {
		if f.Role == wire.RoleBuilt {
			builtFiles = append(builtFiles, wire.Config{Path: f.Path, Data: &wire.Bytes{Data: []byte(f.Text)}})
			readBack.Files = append(readBack.Files, wire.File{Path: f.Path, Data: wire.Bytes{Data: []byte(f.Text)}})
		}
	}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"plan", plan(0)},
		{"plan", plan(1, read)},
		{"plan", plan(2, madeBy...)},
		{"findings", findingsOf(ran(1, string(report)))},
		{"findings", findingsOf(ran(0, ""))},
		{"findings", findingsOf([]wire.Result{read, ranAt(gitRound, 0, 128, "")})},
		{"entries", wire.EntriesRequest{Gathered: gathered(placed), Target: target}},
		{"build", build},
		{"plan", forConfig(builtText)},
		{"plan", forConfig(`{"rules":{}}`)},
		{"findings", findingsOf(ran(0, `{"fails":[],"warnings":[]}`))},
		{"build", refused},
		{"entries", wire.EntriesRequest{Gathered: gathered(builtFiles), Target: target}},
		{"entries", wire.EntriesRequest{Gathered: gathered(nil, readBack), Target: target}},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
