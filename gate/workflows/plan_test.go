package workflows

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const (
	planFile   = ".github/workflows/plan.yml"
	planScript = "gate/plan.sh"
	planCall   = "birdtable/ci/.github/workflows/content.yml@main"
)

// planWith is every input plan.yml gives content.yml but validate-minutes: no command but gate/plan.sh.
var planWith = map[string]any{
	"select":        "off",
	"validate":      "sh " + planScript + " ${{ matrix.shard }} ${{ strategy.job-total }}",
	"links":         false,
	"secrets-range": false,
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
	// job-total is the number of legs, so the shards are 1 to it, each once.
	if !reflect.DeepEqual(j.Strategy, map[string]any{"fail-fast": false, "matrix": map[string]any{"shard": []any{1, 2, 3, 4}}}) {
		out = append(out, "the plan job's matrix is not the shards 1 to 4, fail-fast off")
	}
	with := maps.Clone(j.With)
	if m, ok := with["validate-minutes"].(int); !ok || m < 1 || m > 90 {
		out = append(out, "validate-minutes is not a whole number from 1 to 90, which content.yml takes")
	}
	delete(with, "validate-minutes")
	if !maps.Equal(with, planWith) {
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
		{"a shard is left out", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").Strategy["matrix"] = map[string]any{"shard": []any{1, 2, 4}}
		}},
		{"a red shard stops the others", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "plan").Strategy, "fail-fast") }},
		{"another workflow", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").Uses = tagPushCall + "main" }},
		{"another command", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").With["validate"] = "sh " + releaseScript }},
		{"an extra check", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plan").With["extra-checks"] = `[{"run":"gate/release-tags.sh"}]`
		}},
		{"more minutes than content.yml takes", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").With["validate-minutes"] = 91 }},
		{"no minutes of its own", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "plan").With, "validate-minutes") }},
		{"another input of the call", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").With["prepare"] = "gate/ci-prepare.sh" }},
	})
	var code []string
	for _, l := range strings.Split(read(t, planScript), "\n") {
		if l != "" && !strings.HasPrefix(l, "#") {
			code = append(code, l)
		}
	}
	if !slices.Equal(code, []string{"exec sh " + releaseScript + ` --plan-only --shard "$1" "$2"`}) {
		t.Errorf("%s runs %q, not the plan alone", planScript, code)
	}
}

// TestEveryUnreleasedBundleIsPlannedInOneShard runs release-tags.sh's four shards over the repository's bundles,
// ledger and shard times, with the stub plan. Each version folder with no RELEASES line is planned by exactly one
// shard, and no other bundle is. Planted: a bundle no shard takes and a bundle two take.
func TestEveryUnreleasedBundleIsPlannedInOneShard(t *testing.T) {
	t.Parallel()
	manifests, err := filepath.Glob(filepath.FromSlash("../../plugins/*/*/plugin.json"))
	if err != nil || len(manifests) == 0 {
		t.Fatalf("no bundle found: %v", err)
	}
	ledger := read(t, releaseRecords)
	files := []string{"plugins/unlisted/1.0.0/plugin.json"}
	for _, m := range manifests {
		files = append(files, strings.TrimPrefix(filepath.ToSlash(m), "../../"))
	}
	var want []string
	for _, f := range files {
		part := strings.Split(f, "/")
		if tag := part[1] + "/v" + part[2]; !strings.Contains("\n"+ledger, "\n"+tag+" ") {
			want = append(want, tag)
		}
	}
	slices.Sort(want)
	planned := func(script string) []string {
		r := newTagsRepo(t, files...)
		for name, text := range map[string]string{releaseRecords: ledger, "gate/plugins.sh": script} {
			if err := os.WriteFile(filepath.Join(r.dir, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		var got []string
		for _, shard := range []string{"1", "2", "3", "4"} {
			said, tags, _, err := r.releaseTags(t, "--plan-only", "--shard", shard, "4")
			if err != nil || len(tags) != 0 {
				t.Fatalf("shard %s: %v, tags %q\n%s", shard, err, tags, said)
			}
			for line := range strings.Lines(said) {
				if rest, ok := strings.CutPrefix(line, "release: plan: "); ok {
					tag, _, _ := strings.Cut(rest, " ")
					got = append(got, tag)
				}
			}
		}
		slices.Sort(got)
		return got
	}
	script := read(t, "gate/plugins.sh")
	if got := planned(script); !slices.Equal(got, want) {
		t.Fatalf("the shards plan %q, want each of %q once", got, want)
	}
	for name, plant := range map[string]string{
		"a bundle no shard takes":  "if (best == want && i != 1) print",
		"a bundle two shards take": "if (best == want || i == 1) print",
	} {
		s := strings.Replace(script, "if (best == want) print", plant, 1)
		if s == script {
			t.Fatalf("plant %q changes nothing", name)
		}
		if slices.Equal(planned(s), want) {
			t.Errorf("plant %q: judged sound", name)
		}
	}
}
