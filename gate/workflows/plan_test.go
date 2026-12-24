package workflows

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

const planFile = ".github/workflows/plan.yml"

// planProblems is what is wrong with plan.yml: a person dispatches it, its token only reads, and its one job
// plans on main and does nothing else.
func planProblems(w callerWorkflow) []string {
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "runs on "+strings.Join(keys, ", ")+", not workflow_dispatch alone")
	}
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "the workflow's token is not contents: read alone")
	}
	j := w.Jobs["plan"]
	if len(w.Jobs) != 1 || j == nil {
		return append(out, "the one job is not plan")
	}
	if len(j.Permissions) != 0 || j.Secrets != nil || j.Uses != "" {
		out = append(out, "the plan job sets a token, a secret or a call of its own")
	}
	if got := conditions(j.If); !slices.Equal(got, conditions("github.ref == 'refs/heads/main'")) {
		out = append(out, "the plan job's if is "+j.If+", not main alone")
	}
	var runs []string
	for _, s := range j.Steps {
		if s.Run != "" {
			runs = append(runs, strings.TrimSpace(s.Run))
		}
	}
	if !slices.Equal(runs, []string{`sh gate/release-tags.sh --plan-only "$PLUGIN_LIST"`}) {
		out = append(out, "the plan job runs more or other than release-tags.sh --plan-only")
	}
	return out
}

// TestThePlanWorkflowOnlyPlans holds plan.yml to its comment. Each plant gives it a way to tag or to write.
func TestThePlanWorkflowOnlyPlans(t *testing.T) {
	t.Parallel()
	holdsCaller(t, planFile, planProblems, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"the token writes", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the job takes a token of its own", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").Permissions = map[string]string{"contents": "write"}
		}},
		{"off main too", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").If = "" }},
		{"it tags", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").Steps = []callerStep{{Run: `sh gate/release-tags.sh "$PLUGIN_LIST"`}}
		}},
	})
}
