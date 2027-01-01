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
const recording = "testdata/recordings/0.12.0/0-0.files"

// recorded is the read of the placed script.
func recorded(t *testing.T) wire.Result {
	t.Helper()
	const placed = ".gragas/presets/shellcheck/run.sh"
	text, err := os.ReadFile(filepath.Join(bundle, recording, placed))
	if err != nil {
		t.Fatal(err)
	}
	return wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: placed, Data: wire.Bytes{Data: text}}}}
}

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

// TestCases holds testdata/cases to what this package answers, so gragas plugin test judges the same.
func TestCases(t *testing.T) {
	placed := conf(script(warnings))
	gathered := func(config []wire.Config, have ...wire.Result) wire.Gathered {
		return wire.Gathered{ToolVersion: "0.12.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
	}
	ran := func(exit int, stdout string) wire.Result {
		return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte{}}, Cut: new(bool), Files: []wire.File{}}
	}
	findingsOf := func(run wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(placed, run), Fixtures: []string{"publish"}}
	}
	request := wire.BuildRequest{ToolVersion: "0.12.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry(severityKey, `"warning"`, wire.SeverityError, "supply.workflows.4")}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/shellcheck"}
	changed := conf(script(warnings) + "exit 0\n")
	unread := []wire.Config{{Path: placed[0].Path}}
	optioned := entry(severityKey, `"warning"`, wire.SeverityError, "supply.workflows.4")
	optioned.Options = wire.Value(`{"x":1}`)
	refused := request
	refused.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{optioned}}}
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
		{"findings", findingsOf(ran(0, `{"comments":[]}`))},
		{"entries", wire.EntriesRequest{Gathered: gathered(unread, recorded(t)), Target: target}},
		{"plan", wire.PlanRequest{Gathered: gathered(changed), For: wire.ForConfig, Target: target, Fixtures: []string{}}},
		{"build", refused},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}
