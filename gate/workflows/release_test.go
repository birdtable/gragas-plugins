package workflows

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// releaseFile is the workflow that tags plugin bundles: a person dispatches it on main with the tags. Its proof
// job calls go-release-proof.yml, which finds the green whole-tree run of the commit's tree among test.yml's
// runs; its release job tags only that tree, and only once the proof is green.
const releaseFile = ".github/workflows/release.yml"

// The release job's check that it tags the proved tree: the proof's tree comes in through env, never pasted
// into the script, and HEAD's tree must be it before any plan.
const (
	provedTreeEnv  = "PROVED_TREE"
	provedTreeFrom = "${{ needs.proof.outputs.proved-tree }}"
	provedTreeTest = `[ "$(git rev-parse 'HEAD^{tree}')" = "$PROVED_TREE" ]`
)

// The release job runs on main, once the proof says proved, and on nothing else.
var releaseConditions = conditions("github.ref == 'refs/heads/main' && needs.proof.outputs.proved == 'true'")

// The settings of go-release-proof.yml that release.yml may pass. tag-sha is not among them: the commit proved
// is the one the run is dispatched at, never one a person names.
var releaseProofSettings = []string{"api", "batch-branch", "build-targets", "modules", "os", "os-proof", "os-proof-paths", "pages", "proof-sources", "workflow-paths"}

// The proof sources a release may rest on: a run that tested main's tree. label, a pull request's run, is
// not one.
var releaseProofSources = []string{"batch", "merge_group", "nightly", "push"}

// wholeTreeCallers are the workflows whose runs can prove a tree: those that call go-lib.yml or
// go-nightly.yml and run a verdict with proof.
func wholeTreeCallers(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		w, err := parseCaller(read(t, name))
		if err != nil {
			continue
		}
		for _, j := range w.Jobs {
			if strings.HasPrefix(j.Uses, goLibCall) || strings.HasPrefix(j.Uses, "birdtable/ci/.github/workflows/go-nightly.yml@") {
				out = append(out, name)
				break
			}
		}
	}
	return out
}

// TestTheReleaseWorkflowTagsOnlyWhatPlanPassed holds the release workflow to its comment: a person
// dispatches it on main alone; the proof job calls go-release-proof.yml, pinned, reading only actions and
// contents, over test.yml's whole-tree runs, with Windows and macOS reported and never a condition; the
// release job runs only on main once the proof says proved, holds HEAD's tree to the proved one before any
// plan, passes its input only through the environment, keeps no credential in its checkout, and runs every
// plan before the one atomic push of tags, and each tag is rebuilt after it. Each plant breaks one of those
// and must be judged unsound. Plants change the parsed workflow, so they hold whatever the file's layout.
func TestTheReleaseWorkflowTagsOnlyWhatPlanPassed(t *testing.T) {
	t.Parallel()
	callers := wholeTreeCallers(t)
	check := func(w callerWorkflow) []string { return releaseProblems(w, callers) }
	proofWith := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").With[k] = v }
	}
	run := func(old, repl string) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { replaceRun(t, job(t, w, "release"), old, repl) }
	}
	holdsCaller(t, releaseFile, check, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"the workflow's token writes contents", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the workflow's token reads actions", func(t *testing.T, w *callerWorkflow) { w.Permissions["actions"] = "read" }},
		{"the release job's token gains another permission", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release").Permissions["pull-requests"] = "write"
		}},
		{"the proof job's token writes", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").Permissions["contents"] = "write" }},
		{"the proof job's token gains another permission", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "proof").Permissions["id-token"] = "write"
		}},
		{"no proof job", func(t *testing.T, w *callerWorkflow) { delete(w.Jobs, "proof") }},
		{"a third job", func(t *testing.T, w *callerWorkflow) { w.Jobs["extra"] = &callerJob{} }},
		{"the proof by its branch", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").Uses = releaseProofCall + "main" }},
		{"another shared workflow proves", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "proof")
			j.Uses = strings.Replace(j.Uses, "go-release-proof.yml", "go-lib.yml", 1)
		}},
		{"the proof skipped by an if", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").If = "false" }},
		{"a person names the commit", proofWith("tag-sha", "${{ inputs.sha }}")},
		{"a label run proves", proofWith("proof-sources", "push,label")},
		{"a run that proves no tree proves", proofWith("workflow-paths", `[".github/workflows/test.yml", ".github/workflows/golden-update.yml"]`)},
		{"no workflow proves", proofWith("workflow-paths", `[]`)},
		{"the systems made a condition", proofWith("os-proof", "require")},
		{"the systems not reported", proofWith("os-proof", "off")},
		{"a setting go-release-proof does not know", proofWith("target-repository", "birdtable/other")},
		{"the release needs no proof", func(t *testing.T, w *callerWorkflow) { job(t, w, "release").Needs = nil }},
		{"the release runs whatever the proof says", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release").If = "always() && github.ref == 'refs/heads/main'"
		}},
		{"the release does not read proved", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release").If = "github.ref == 'refs/heads/main'"
		}},
		{"any branch may release", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release").If = "needs.proof.outputs.proved == 'true'"
		}},
		{"the checkout keeps its credential", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "release")
			j.Steps[step(t, j, "actions/checkout@")].With["persist-credentials"] = true
		}},
		{"the tree is not held to the proof", run(provedTreeTest, `true`)},
		{"the proved tree is pasted into a script", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "release")
			i := step(t, j, provedTreeEnv)
			j.Steps[i].Run = strings.Replace(j.Steps[i].Run, `"$PROVED_TREE"`, `"`+provedTreeFrom+`"`, 1)
		}},
		{"the proved tree from elsewhere", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "release")
			j.Steps[step(t, j, provedTreeEnv)].Env[provedTreeEnv] = "${{ inputs.tree }}"
		}},
		{"the tree held after the plan", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "release")
			i, p := step(t, j, provedTreeEnv), step(t, j, `sh gate/release.sh plan "$tag"`)
			j.Steps[i], j.Steps[p] = j.Steps[p], j.Steps[i]
		}},
		{"the input is pasted into a script", run(`read -r -a tags <<< "$TAGS"`, `read -r -a tags <<< "${{ inputs.tags }}"`)},
		{"no plan runs", run(`said=$(sh gate/release.sh plan "$tag")`, `said="release: plan: $tag at 0: bundle: sha256:`+strings.Repeat("0", 64)+`"`)},
		{"the push is not atomic", run("push --atomic", "push")},
		{"no tag is rebuilt", run(`said=$(sh gate/release.sh tagged "$tag")`, `said=""`)},
	})
}

// releaseProblems is what is wrong with release.yml, the parsed form. callers are the workflows whose runs
// may prove a tree.
func releaseProblems(w callerWorkflow, callers []string) []string {
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "runs on "+strings.Join(keys, ", ")+", not workflow_dispatch alone")
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, "the workflow's token is not contents: read alone")
	}
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"proof", "release"}) {
		return append(out, fmt.Sprintf("holds the jobs %v, not proof and release", keys))
	}
	out = append(out, releaseProofProblems(w.Jobs["proof"], callers)...)
	return append(out, releaseJobProblems(w.Jobs["release"])...)
}

// releaseProofProblems is what is wrong with the proof job: its call, its token and its settings.
func releaseProofProblems(j *callerJob, callers []string) []string {
	var out []string
	if !strings.HasPrefix(j.Uses, releaseProofCall) || !pinnedUse.MatchString(j.Uses) {
		out = append(out, fmt.Sprintf("the proof job calls %q, not %s pinned by a full commit", j.Uses, releaseProofCall))
	}
	if j.If != "" {
		out = append(out, "the proof job has an if: ("+j.If+")")
	}
	if !maps.Equal(j.Permissions, map[string]string{"contents": "read", "actions": "read"}) {
		out = append(out, fmt.Sprintf("the proof job's token is %v, not contents: read and actions: read alone", j.Permissions))
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if !slices.Contains(releaseProofSettings, k) {
			out = append(out, "the proof job sets "+k+", which release.yml may not")
		}
	}
	if paths, err := jsonList(j.With["workflow-paths"]); err != nil {
		out = append(out, "the proof job's workflow-paths: "+err.Error())
	} else {
		if len(paths) == 0 {
			out = append(out, "the proof job's workflow-paths is empty")
		}
		for _, p := range paths {
			if !slices.Contains(callers, p) {
				out = append(out, fmt.Sprintf("the proof job reads the runs of %s, which is not a whole-tree caller of birdtable/ci (%v)", p, callers))
			}
		}
	}
	if v, ok := j.With["proof-sources"]; ok {
		for _, s := range strings.FieldsFunc(fmt.Sprint(v), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
			if !slices.Contains(releaseProofSources, s) {
				out = append(out, "the proof job's proof-sources holds "+s+", which is no run of main's tree")
			}
		}
	}
	if v, ok := j.With["os-proof"]; ok && v != "report" {
		out = append(out, fmt.Sprintf("the proof job's os-proof is %v: every system is reported and none is a condition", v))
	}
	return out
}

// releaseJobProblems is what is wrong with the release job: when it runs, its token, and its steps' order.
func releaseJobProblems(j *callerJob) []string {
	var out []string
	if got := conditions(j.If); !slices.Equal(got, releaseConditions) {
		out = append(out, fmt.Sprintf("the release job's if is %q, not main once the proof says proved", j.If))
	}
	if got := needsOf(j.Needs); !slices.Equal(got, []string{"proof"}) {
		out = append(out, fmt.Sprintf("the release job needs %v, not the proof alone", got))
	}
	if j.COE != nil {
		out = append(out, fmt.Sprint("the release job sets continue-on-error: ", j.COE))
	}
	if len(j.Permissions) != 1 || j.Permissions["contents"] != "write" {
		out = append(out, "the release job's token is not contents: write alone")
	}
	held, plan, push, tagged := -1, -1, -1, -1
	for i, s := range j.Steps {
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
			out = append(out, "the checkout keeps its credential")
		}
		if strings.Contains(s.Run, "${{") {
			out = append(out, "step "+s.Name+" pastes an expression into its script: pass it through env")
		}
		if strings.Contains(s.Run, provedTreeTest) {
			if s.Env[provedTreeEnv] != provedTreeFrom {
				out = append(out, fmt.Sprintf("step %s holds HEAD's tree to %s=%v, not %s", s.Name, provedTreeEnv, s.Env[provedTreeEnv], provedTreeFrom))
			}
			held = i
		}
		if strings.Contains(s.Run, `sh gate/release.sh plan "$tag"`) {
			plan = i
		}
		if strings.Contains(s.Run, " push ") {
			if !strings.Contains(s.Run, "push --atomic ") {
				out = append(out, "step "+s.Name+" pushes, and not atomically")
			}
			push = i
		}
		if strings.Contains(s.Run, `sh gate/release.sh tagged "$tag"`) {
			tagged = i
		}
	}
	switch {
	case held < 0:
		out = append(out, "no step holds HEAD's tree to the proved tree")
	case plan < 0:
		out = append(out, "no step runs release.sh plan")
	case push < 0:
		out = append(out, "no step pushes the tags")
	case tagged < 0:
		out = append(out, "no step runs release.sh tagged")
	case held >= plan || plan >= push || push >= tagged:
		out = append(out, "the steps are not the tree held, then plan, then push, then tagged")
	}
	return out
}
