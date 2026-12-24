package workflows

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	planFile   = ".github/workflows/plan.yml"
	planScript = "gate/plan.sh"
	planCall   = "birdtable/ci/.github/workflows/content.yml@main"
)

// planWith is every input plan.yml gives content.yml: no command of its own but gate/plan.sh.
var planWith = map[string]any{
	"select":        "off",
	"validate":      "true",
	"links":         false,
	"secrets-range": false,
	"extra-checks":  `[{"run":"gate/plan.sh","timeout":60,"go-version-file":"go.work"}]`,
}

// planProblems is what is wrong with plan.yml: a person dispatches it with no input, its token only reads, and
// its one job is the call of content.yml that runs gate/plan.sh.
func planProblems(w callerWorkflow) []string {
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "runs on "+strings.Join(keys, ", ")+", not workflow_dispatch alone")
	}
	if w.On["workflow_dispatch"] != nil {
		out = append(out, "the dispatch takes an input")
	}
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "the workflow's token is not contents: read alone")
	}
	j := w.Jobs["plan"]
	if len(w.Jobs) != 1 || j == nil {
		return append(out, "the one job is not plan")
	}
	if j.If != "" || len(j.Permissions) != 0 || j.Secrets != nil || len(j.Steps) != 0 || len(j.Env) != 0 {
		out = append(out, "the plan job is a call and nothing else: no if:, no step, no env:, no token, no secret")
	}
	if j.Uses != planCall {
		out = append(out, "the plan job calls "+j.Uses+", not "+planCall)
	}
	if !maps.Equal(j.With, planWith) {
		out = append(out, "the plan job's inputs are not the plan's")
	}
	return out
}

// TestThePlanWorkflowOnlyPlans holds plan.yml and the script it runs to plan.yml's comment. Each plant gives it
// a way to tag, to write or to run something else.
func TestThePlanWorkflowOnlyPlans(t *testing.T) {
	t.Parallel()
	holdsCaller(t, planFile, planProblems, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"an input", func(t *testing.T, w *callerWorkflow) { w.On["workflow_dispatch"] = map[string]any{"inputs": nil} }},
		{"the token writes", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the job takes a token of its own", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").Permissions = map[string]string{"contents": "write"}
		}},
		{"an added step", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").Steps = []callerStep{{Uses: "actions/checkout@v7"}}
		}},
		{"another workflow", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").Uses = tagPushCall + "main" }},
		{"another check", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").With["extra-checks"] = `[{"run":"gate/release-tags.sh"}]`
		}},
		{"another input of the call", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").With["prepare"] = "gate/ci-prepare.sh" }},
	})
	var code []string
	for _, l := range strings.Split(read(t, planScript), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			code = append(code, l)
		}
	}
	if !slices.Equal(code, []string{"exec sh " + releaseScript + " --plan-only"}) {
		t.Errorf("%s runs %q, not the plan alone", planScript, code)
	}
}
