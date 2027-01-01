package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

// recording is the built script the entries case with a read was read over, as testdata/recordings holds it.
const recording = "testdata/recordings/0.3.25/0-0.files"

// recorded is the read of the placed script.
func recorded(t *testing.T) wire.Result {
	t.Helper()
	const placed = ".gragas/presets/publint/run.mjs"
	text, err := os.ReadFile(filepath.Join(bundle, recording, placed))
	if err != nil {
		t.Fatal(err)
	}
	return wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: placed, Data: wire.Bytes{Data: text}}}}
}

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

// TestCases holds testdata/cases to what this package answers, so gragas plugin test judges the same.
func TestCases(t *testing.T) {
	placed := conf(script(built{Rules: map[string]string{targetsKey: "error", "USE_FILES": "off"}}))
	unchecked := entry("FILE_DOES_NOT_EXIST", "", "own.unchecked")
	unchecked.Off = true
	gathered := wire.Gathered{ToolVersion: "0.3.25", Scratch: "/scratch", Config: placed, Have: []wire.Result{}}
	request := wire.BuildRequest{ToolVersion: "0.3.25", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "ts.packages.1"), unchecked}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{{Rule: "ts.packages.1", Folders: []string{"examples"}}, {Rule: "own.unchecked", Folders: []string{"examples"}}}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/publint"}
	changed := conf(script(built{Rules: map[string]string{targetsKey: "error"}}) + "process.exit(0)\n")
	unread := wire.Gathered{ToolVersion: "0.3.25", Scratch: "/scratch", Config: []wire.Config{{Path: placed[0].Path}}, Have: []wire.Result{recorded(t)}}
	plain := request
	plain.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "ts.packages.1")}}}
	plain.LeftOut = []wire.RuleLeftOut{}
	optioned := entry(targetsKey, wire.SeverityError, "ts.packages.1")
	optioned.Options = wire.Value(`{"x":1}`)
	refused := plain
	refused.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{optioned}}}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"entries", wire.EntriesRequest{Gathered: gathered, Target: target}},
		{"build", request},
		{"entries", wire.EntriesRequest{Gathered: unread, Target: target}},
		{"plan", wire.PlanRequest{Gathered: gathered, For: wire.ForConfig, Target: target, Fixtures: []string{}}},
		{"plan", wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "0.3.25", Scratch: "/scratch", Config: changed, Have: []wire.Result{}}, For: wire.ForConfig, Target: target, Fixtures: []string{}}},
		{"build", plain},
		{"build", refused},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
