package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// realTool is the zizmor that gate/ci-prepare.sh and the Taskfile place from tools.yaml's row, seen from this
// package's folder.
const realTool = "../../.tools/bin/zizmor"

func pinnedZizmor(t *testing.T) string {
	t.Helper()
	tool, err := exec.LookPath(realTool)
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s, so no workflow was held to the tool: %v", realTool, err)
		}
		t.Skipf("did not run: no %s, so no workflow was held to the tool", realTool)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), tool, "--version").CombinedOutput(); err != nil || !strings.HasPrefix(string(out), "zizmor 1.32.0") {
		t.Fatalf("%s is not the pinned release (%v): %s", realTool, err, out)
	}
	return tool
}

// auditedBy plans a run over one workflow, runs the planned words with the real tool, and gives the plugin's
// reading of what it printed: the audits it reports.
func auditedBy(t *testing.T, tool, text string) []string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	g := gathered(nil)
	g.Scratch = dir
	plan, err := Zizmor{}.Plan(wire.PlanRequest{Gathered: g, For: wire.ForRun, Target: "source", Fixtures: []string{workflow}})
	if err != nil {
		t.Fatal(err)
	}
	run := plan.Steps[0].Run
	for _, f := range append(run.Place, wire.File{Path: workflow, Data: wire.Bytes{Data: []byte(text)}}) {
		at := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, f.Data.Data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	args := make([]string, len(run.Argv))
	for i, a := range run.Argv {
		args[i] = strings.ReplaceAll(a, "{scratch}", dir)
	}
	cmd := exec.CommandContext(t.Context(), tool, args...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	exit := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatal(err)
		}
		exit = ee.ExitCode()
	}
	cut := false
	result := wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: stdout}, Stderr: &wire.Bytes{Data: []byte(stderr.String())}, Cut: &cut, Files: []wire.File{}}
	g.Have = []wire.Result{result}
	got, err := Zizmor{}.Findings(wire.FindingsRequest{Gathered: g, Fixtures: []string{workflow}})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Ran {
		t.Fatalf("did not run: %s", got.Why)
	}
	var keys []string
	for _, f := range got.Findings {
		keys = append(keys, f.Key)
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// TestTheToolsPermissionFindings holds the run to the real tool over workflows whose permissions are too wide.
// Risk: zizmor ranks them below its default persona in a workflow with one job, and they read as clean. The docker
// row holds what the README says of a docker:// step: the run reports nothing of its tag.
func TestTheToolsPermissionFindings(t *testing.T) {
	tool := pinnedZizmor(t)
	// No name and no concurrency group: each of them is a finding of a stricter persona, which is not to be shown.
	const (
		onPush  = "on: push\n"
		onCall  = "on:\n  workflow_call:\n"
		oneJob  = "jobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
		wideJob = "jobs:\n  check:\n    permissions: write-all\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
	)
	wide := []string{"excessive-permissions"}
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"write-all at the top":             {onPush + "permissions: write-all\n" + oneJob, wide},
		"read-all at the top":              {onPush + "permissions: read-all\n" + oneJob, wide},
		"one write scope at the top":       {onPush + "permissions:\n  contents: write\n" + oneJob, wide},
		"write-all, workflow_call alone":   {onCall + "permissions: write-all\n" + oneJob, wide},
		"read-all, workflow_call alone":    {onCall + "permissions: read-all\n" + oneJob, wide},
		"write scope, workflow_call alone": {onCall + "permissions:\n  contents: write\n" + oneJob, wide},
		"a job's own write-all":            {onPush + "permissions: {}\n" + wideJob, wide},
		"no permissions block":             {onPush + oneJob, wide},
		"contents read at the top":         {onPush + "permissions:\n  contents: read\n" + oneJob, nil},
		"a docker image by its tag":        {onPush + "permissions:\n  contents: read\n" + oneJob + "      - uses: docker://alpine:3.20\n", nil},
	} {
		t.Run(name, func(t *testing.T) {
			if got := auditedBy(t, tool, c.text); !slices.Equal(got, c.want) {
				t.Errorf("the run reports %v, want %v", got, c.want)
			}
		})
	}
}
