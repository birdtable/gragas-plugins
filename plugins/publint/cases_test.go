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
	placed := conf(script(built{Rules: map[string]string{targetsKey: "error", "USE_FILES": "off"}}))
	unchecked := entry("FILE_DOES_NOT_EXIST", "", "own.unchecked")
	unchecked.Off = true
	gathered := wire.Gathered{ToolVersion: "0.3.25", Scratch: "/scratch", Config: placed, Have: []wire.Result{}}
	request := wire.BuildRequest{ToolVersion: "0.3.25", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "ts.packages.1"), unchecked}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{{Rule: "ts.packages.1", Folders: []string{"examples"}}, {Rule: "own.unchecked", Folders: []string{"examples"}}}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/publint"}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"entries", wire.EntriesRequest{Gathered: gathered, Target: target}},
		{"build", request},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
