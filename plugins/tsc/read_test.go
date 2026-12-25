package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// readPlan is the plan of a config read of the config of this name and text.
func readPlan(t *testing.T, name, text string, round int, have []wire.Result) (wire.PlanResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Plan(wire.PlanRequest{
		For: wire.ForConfig, Target: "source", ToolVersion: "6.0.3", Round: round, Have: have,
		Config: []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}},
	})
}

// TestAConfigReadPrintsItsOwnConfig: the print is of a config beside the project's that extends it and names one empty
// file, so an "include" that matches nothing in the read's folder does not stop tsc.
func TestAConfigReadPrintsItsOwnConfig(t *testing.T) {
	res, err := readPlan(t, "tsconfig.build.json", `{"include":["src"]}`, 0, []wire.Result{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Steps) != 1 || res.Steps[0].Run == nil {
		t.Fatalf("steps %v, want one run", res.Steps)
	}
	run := res.Steps[0].Run
	if !slices.Contains(run.Argv, "{scratch}/"+readConfig) || slices.Contains(run.Argv, "{scratch}/tsconfig.build.json") {
		t.Errorf("argv %q does not print %s", run.Argv, readConfig)
	}
	placed := map[string]string{}
	for _, f := range run.Place {
		placed[f.Path] = string(f.Data.Raw())
	}
	want := `{"extends":"./tsconfig.build.json","files":["gragas-showconfig.ts"]}`
	if placed[readConfig] != want {
		t.Errorf("%s is %q, want %q", readConfig, placed[readConfig], want)
	}
	if text, ok := placed[readSource]; !ok || text != "" || len(placed) != 2 {
		t.Errorf("placed %v, want the config and one empty source", placed)
	}
}

// TestAConfigReadNeverWritesOverAProjectFile: a config or a base of one of the two names is refused.
func TestAConfigReadNeverWritesOverAProjectFile(t *testing.T) {
	if _, err := readPlan(t, readConfig, `{}`, 0, []wire.Result{}); err == nil {
		t.Errorf("a config named %s is read", readConfig)
	}
	base := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: readSource, Data: wire.Bytes{Data: []byte(`{}`)}}}}}
	if _, err := readPlan(t, "tsconfig.json", `{"extends":"./`+readSource+`"}`, 1, base); err == nil {
		t.Errorf("a base named %s is read", readSource)
	}
}

// TestAConfigWithReferencesIsRead: tsc --showConfig opens no referenced project.
func TestAConfigWithReferencesIsRead(t *testing.T) {
	res, err := readPlan(t, "tsconfig.json", `{"references":[{"path":"./b"}],"include":["src"]}`, 0, []wire.Result{})
	if err != nil || len(res.Steps) != 1 || res.Steps[0].Run == nil {
		t.Fatalf("steps %v, err %v, want one run", res.Steps, err)
	}
}

// TestAnEmptyFilesListIsRefused: tsc refuses it with TS18002, and the placed config would hide that.
func TestAnEmptyFilesListIsRefused(t *testing.T) {
	_, err := readPlan(t, "tsconfig.json", `{"files":[]}`, 0, []wire.Result{})
	if err == nil || !strings.Contains(err.Error(), "TS18002") {
		t.Errorf("err %v, want TS18002", err)
	}
	if _, err := readPlan(t, "tsconfig.json", `{"files":[],"references":[{"path":"./b"}]}`, 0, []wire.Result{}); err != nil {
		t.Errorf("a config that only references is refused: %v", err)
	}
}

// TestAFailedPrintGivesTheWordsOfTsc: tsc writes its errors to stdout, and the placed name is not shown.
func TestAFailedPrintGivesTheWordsOfTsc(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	exit := 1
	const scratchDir = "/tmp/gragas-scratch-1"
	_, err = p.Entries(wire.EntriesRequest{
		ToolVersion: "6.0.3", Scratch: scratchDir,
		Config: []wire.Config{{Path: "tsconfig.json"}},
		Have:   []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte("gragas-showconfig.json(1,2): error TS5023: Unknown compiler option '" + scratchDir + "/x'.\n")}}},
	})
	if err == nil || !strings.Contains(err.Error(), "TS5023") || strings.Contains(err.Error(), readConfig) || strings.Contains(err.Error(), scratchDir) {
		t.Errorf("err %v, want TS5023 of tsconfig.json", err)
	}
}
