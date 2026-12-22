package workflows

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

const pluginRecordFile = ".github/workflows/plugin-record.yml"

// The one line the job runs, and the env it passes the dispatch's input in.
const (
	recordRun    = `go run ./gate/record "$PLUGIN" "$OUT"`
	recordPlugin = "${{ inputs.plugin || github.ref_name }}"
)

// This trial branch alone runs each job's steps below: the record, and the script that shows a node tool's
// stderr.
var recordRuns = map[string][]string{
	"node-tools":   {"sh gate/record-stderr.sh tsc", "sh gate/record-stderr.sh dependency-cruiser"},
	"record":       {recordRun, "sh gate/record-stderr.sh eslint", "sh gate/record-answers.sh"},
	"record-macos": {recordRun, "sh gate/record-stderr.sh eslint", "sh gate/record-answers.sh"},
}

var readOnly = map[string]string{"contents": "read"}

// pluginRecordProblems: dispatch or a push to record/<plugin> alone, a token that reads the contents and nothing else, no secret, a
// checkout that keeps no credential, every action at a full commit, one run step that is gate/record's, and
// the input passed to it in the environment, never written into a script.
func pluginRecordProblems(w callerWorkflow) []string {
	var out []string
	bad := func(format string, a ...any) { out = append(out, fmt.Sprintf(format, a...)) }
	if got := slices.Sorted(maps.Keys(w.On)); !slices.Equal(got, []string{"push", "workflow_dispatch"}) || fmt.Sprint(w.On["push"]) != "map[branches:[record/*]]" {
		bad("runs on %v with push %v, not by dispatch and record/* alone", got, w.On["push"])
	}
	if !maps.Equal(w.Permissions, readOnly) {
		bad("permissions are %v", w.Permissions)
	}
	// This trial branch alone has more than one job; each is held to every rule below.
	if got := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(got, []string{"node-tools", "record", "record-macos"}) {
		bad("the jobs are %v", got)
	}
	for name, j := range w.Jobs {
		var runs []string
		if j.Secrets != nil || j.Uses != "" || j.Env != nil || !maps.Equal(j.Permissions, readOnly) {
			bad("job %s holds a secret, a call, an env of its own or other permissions", name)
		}
		for _, s := range j.Steps {
			if s.Uses != "" && !pinnedUse.MatchString(s.Uses) {
				bad("%s is not at a full commit", s.Uses)
			}
			if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
				bad("the checkout keeps its credential")
			}
			for k, v := range s.Env {
				if k != "PLUGIN" && k != "OUT" || strings.Contains(fmt.Sprint(v), "secrets.") || strings.Contains(fmt.Sprint(v), "github.token") {
					bad("a step's env holds %s: %v", k, v)
				}
			}
			if s.Run != "" {
				runs = append(runs, s.Run)
				if s.Run == recordRun && s.Env["PLUGIN"] != recordPlugin {
					bad("a step runs %q with PLUGIN %v", s.Run, s.Env["PLUGIN"])
				}
			}
		}
		if !slices.Equal(runs, recordRuns[name]) {
			bad("job %s runs %q", name, runs)
		}
	}
	return out
}

// TestTheRecordWorkflowReadsAndNothingElse: plugin-record.yml runs a branch's code, so it must hold nothing
// worth taking and write nothing. Planted failures: each is judged unsound.
func TestTheRecordWorkflowReadsAndNothingElse(t *testing.T) {
	t.Parallel()
	step := func(t *testing.T, w *callerWorkflow, has func(callerStep) bool) *callerStep {
		t.Helper()
		j := job(t, w, "record")
		i := slices.IndexFunc(j.Steps, has)
		if i < 0 {
			t.Fatal("no step to plant in")
		}
		return &j.Steps[i]
	}
	ran := func(s callerStep) bool { return s.Run != "" }
	checkout := func(s callerStep) bool { return strings.HasPrefix(s.Uses, "actions/checkout@") }
	holdsCaller(t, pluginRecordFile, pluginRecordProblems, []callerPlant{
		{"a push to any branch", func(_ *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"a pull request", func(_ *testing.T, w *callerWorkflow) { w.On["pull_request"] = nil }},
		{"a writing token", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "record").Permissions = map[string]string{"contents": "write"}
		}},
		{"a secret", func(t *testing.T, w *callerWorkflow) { step(t, w, ran).Env["OUT"] = "${{ secrets.X }}" }},
		{"the input in the script", func(t *testing.T, w *callerWorkflow) {
			step(t, w, ran).Run = `go run ./gate/record ${{ inputs.plugin }} "$OUT"`
		}},
		{"a kept credential", func(t *testing.T, w *callerWorkflow) { delete(step(t, w, checkout).With, "persist-credentials") }},
		{"an action at a tag", func(t *testing.T, w *callerWorkflow) { step(t, w, checkout).Uses = "actions/checkout@v7" }},
	})
}
