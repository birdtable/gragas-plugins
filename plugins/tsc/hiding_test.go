package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestARunTakesOptionsThatItsCommandLineOverrides(t *testing.T) {
	for _, options := range []string{
		`"noCheck":true`, `"NoCheck":true`, `"noCheck":false`, `"noCheck":null`, `"composite":true`, `"tsBuildInfoFile":"x.tsbuildinfo"`,
		`"generateTrace":"trace"`, `"noEmit":false`, `"incremental":true`, `"outDir":"dist"`, `"declaration":true`,
	} {
		text := `{"compilerOptions":{` + options + `}}`
		if err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)}); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestAPresetRefusesAnOptionThatHidesFindingsOrWritesFiles(t *testing.T) {
	for _, key := range []string{"noCheck", "composite", "tsBuildInfoFile", "generateTrace", "generateCpuProfile"} {
		err := refuseUnknownOptions("6.0.3", []wire.PresetEntry{{Key: key, Value: json.RawMessage(`true`)}})
		refusal(t, err, "/entries/0/key")
	}
	if err := refuseUnknownOptions("6.0.3", []wire.PresetEntry{{Key: "noCheck", Value: json.RawMessage(`false`)}}); err != nil {
		t.Error(err)
	}
}

func TestTheRunsLineEmitsNothingAndChecks(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Plan(wire.PlanRequest{For: wire.ForRun, Target: "source", ToolVersion: "6.0.3", Fixtures: []string{"bad"}, Config: []wire.Config{cfg("tsconfig.json", "{}")}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"--noEmit"`, `"--noCheck","false"`, `"--incremental","true"`, `"--generateTrace","null"`,
		`"--tsBuildInfoFile","{scratch}/gragas.tsbuildinfo"`,
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the plan lacks %s: %s", want, got)
		}
	}
}
