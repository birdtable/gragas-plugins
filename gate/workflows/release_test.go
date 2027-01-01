package workflows

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// releaseFile is the workflow that tags plugin bundles: a person dispatches it on main. Its proof job calls
// go-release-proof.yml, which finds the green whole-tree run of the commit's tree among test.yml's runs; its tags
// job calls birdtable/ci's tag-push.yml, which runs the release-tags task with a token that reads, and pushes the
// tags that task made, once the proof is green. What tag-push.yml does (the digest of the bundle of tags, the
// atomic push, the read back, the records pull request) is birdtable/ci's, held by its own tests.
const releaseFile = ".github/workflows/release.yml"

// The release's call, task, script and record.
const (
	tagPushCall    = "birdtable/ci/.github/workflows/tag-push.yml@"
	releaseTask    = "release-tags"
	releaseScript  = "gate/release-tags.sh"
	releaseRecords = "RELEASES"
	releaseVars    = "PLUGIN=${{ inputs.plugin }}\nEXPECT=${{ inputs.expect }}"
	releaseVerify  = "release-verify\nledger"
	verifyScript   = "gate/release-verify.sh"
)

// The tags job runs on main, once the proof says proved, and on nothing else.
var releaseConditions = conditions("github.ref == 'refs/heads/main' && needs.proof.outputs.proved == 'true'")

// drainBranches is the one glob of a pull request's branch whose run may prove a tree: a drain's, which tests the
// whole tree. test.yml's call names the tree by it, and release.yml's proof finds the run by it. The proof still
// takes such a run only when it is green and holds the proof of the very tree that is released.
const drainBranches = "drain-*"

// releaseVerdict is birdtable/ci's action that is red when a job it needs is red, cancelled or skipped.
const releaseVerdict = "birdtable/ci/actions/verdict@"

// The settings of go-release-proof.yml that release.yml may pass. tag-sha is not among them: the commit proved
// is the one the run is dispatched at, never one a person names.
var releaseProofSettings = []string{"api", "batch-branch", "build-targets", "modules", "modules-from", "os", "os-proof", "os-proof-paths", "pages", "proof-sources", "workflow-paths"}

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
// dispatches it on main alone, naming one plugin; the proof job, which runs only when one is named, calls go-release-proof.yml at @main, reading only actions and
// contents, over test.yml's whole-tree runs, with Windows and macOS reported and never a condition; the
// tags job runs only on main once the proof says proved, calls tag-push.yml at @main, with the
// release-tags task alone, RELEASES as its one record, no source of a person's naming and no step of its own.
// The Taskfile's release-tags runs gate/release-tags.sh and nothing else, the PLUGIN input reaches it as task-vars from the dispatch input alone, and that script runs release.sh plan
// for every tag before it makes the first, pushes nothing and holds no token. A drain's run is the proof the
// release looks for, since a push to main tests nothing; the verdict job is red when the tags job was skipped, so
// a run that tagged nothing never ends green. Each plant breaks one of those and
// must be judged unsound. Plants change the parsed workflow, so they hold whatever the file's layout.
func TestTheReleaseWorkflowTagsOnlyWhatPlanPassed(t *testing.T) {
	t.Parallel()
	callers := wholeTreeCallers(t)
	check := func(w callerWorkflow) []string { return releaseProblems(w, callers) }
	proofWith := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").With[k] = v }
	}
	tagsWith := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "tags").With[k] = v }
	}
	holdsCaller(t, releaseFile, check, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"a pull request runs it", func(t *testing.T, w *callerWorkflow) { w.On["pull_request"] = nil }},
		{"the workflow's token writes contents", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the workflow's token reads actions", func(t *testing.T, w *callerWorkflow) { w.Permissions["actions"] = "read" }},
		{"the tags job's token gains another permission", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").Permissions["actions"] = "write"
		}},
		{"the tags job's token does not write contents", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").Permissions["contents"] = "read"
		}},
		{"the proof job's token writes", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").Permissions["contents"] = "write" }},
		{"the proof job's token gains another permission", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "proof").Permissions["id-token"] = "write"
		}},
		{"no drain's run proves", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "proof").With, "batch-branch") }},
		{"every pull request's run proves", proofWith("batch-branch", "*")},
		{"another branch's run proves", proofWith("batch-branch", "drain*")},
		{"the verdict under the test caller's job name", func(t *testing.T, w *callerWorkflow) {
			w.Jobs["verdict"] = w.Jobs["release-verdict"]
			delete(w.Jobs, "release-verdict")
		}},
		{"no verdict", func(t *testing.T, w *callerWorkflow) { delete(w.Jobs, "release-verdict") }},
		{"the verdict skipped with the tags", func(t *testing.T, w *callerWorkflow) { job(t, w, "release-verdict").If = "" }},
		{"the verdict on main alone", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").If = "always() && github.ref == 'refs/heads/main'"
		}},
		{"the verdict does not read the tags", func(t *testing.T, w *callerWorkflow) { job(t, w, "release-verdict").Needs = "proof" }},
		{"the verdict's red ignored", func(t *testing.T, w *callerWorkflow) { job(t, w, "release-verdict").COE = true }},
		{"the verdict lets the tags be skipped", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].With["may-skip"] = `["tags"]`
		}},
		{"the verdict told the skip was meant", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].With["call-skipped"] = true
		}},
		{"the verdict reads another list", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].With["needs"] = "{}"
		}},
		{"the verdict's step skipped by an if", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].If = "success()"
		}},
		{"the verdict's step passes whatever", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].COE = true
		}},
		{"another action judges", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Steps[0].Uses = "birdtable/ci/actions/nightly-report@main"
		}},
		{"the verdict's token writes", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "release-verdict").Permissions = map[string]string{"contents": "write"}
		}},
		{"no proof job", func(t *testing.T, w *callerWorkflow) { delete(w.Jobs, "proof") }},
		{"the plugin not required", releaseInput("plugin", "required", false)},
		{"the plugin with a default", releaseInput("plugin", "default", "")},
		{"the digests not required", releaseInput("expect", "required", false)},
		{"the digests with a default", releaseInput("expect", "default", "")},
		{"the digests not passed on", tagsWith("task-vars", "PLUGIN=${{ inputs.plugin }}")},
		{"the digests from another input", tagsWith("task-vars", "PLUGIN=${{ inputs.plugin }}\nEXPECT=${{ inputs.plugin }}")},
		{"the proof runs with no plugin named", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").If = "" }},
		{"a job more", func(t *testing.T, w *callerWorkflow) { w.Jobs["extra"] = &callerJob{} }},
		{"the proof by another branch", func(t *testing.T, w *callerWorkflow) { job(t, w, "proof").Uses = releaseProofCall + "dev" }},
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
		{"the tags job needs no proof", func(t *testing.T, w *callerWorkflow) { job(t, w, "tags").Needs = nil }},
		{"the tags run whatever the proof says", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").If = "always() && github.ref == 'refs/heads/main'"
		}},
		{"the tags do not read proved", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").If = "github.ref == 'refs/heads/main'"
		}},
		{"any branch may release", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").If = "needs.proof.outputs.proved == 'true'"
		}},
		{"the tags at a tag", func(t *testing.T, w *callerWorkflow) { job(t, w, "tags").Uses = tagPushCall + "v1" }},
		{"another shared workflow tags", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "tags")
			j.Uses = strings.Replace(j.Uses, "tag-push.yml", "go-release.yml", 1)
		}},
		{"a step of its own", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "tags").Steps = []callerStep{{Run: "git push origin --tags"}}
		}},
		{"a secret passed", func(t *testing.T, w *callerWorkflow) { job(t, w, "tags").Secrets = "inherit" }},
		{"another task", tagsWith("tasks", "release-tags\nrelease-plants")},
		{"no task", tagsWith("tasks", "")},
		{"a source a person names", tagsWith("source", "${{ inputs.sha }}")},
		{"another record", tagsWith("records", "plugins/x/1.0.0/plugin.wasm")},
		{"no record", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "tags").With, "records") }},
		{"no pull request title", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "tags").With, "pr-title") }},
		{"a setting tag-push does not know", tagsWith("force", true)},
		{"the plugin from another input", tagsWith("task-vars", "PLUGIN=${{ inputs.tags }}")},
		{"the variable fixed", tagsWith("task-vars", "PLUGIN=main")},
		{"no verify task", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "tags").With, "verify-tasks") }},
		{"the verify without the ledger", tagsWith("verify-tasks", "release-verify")},
		{"a verify task that tags", tagsWith("verify-tasks", "release-tags\nledger")},
		{"the plugin from another input", tagsWith("task-vars", "PLUGIN=${{ inputs.tags }}")},
		{"a variable pasted whole", tagsWith("task-vars", "PLUGIN=main")},
		{"no verify task", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "tags").With, "verify-tasks") }},
		{"the verify without the ledger", tagsWith("verify-tasks", "release-verify")},
		{"a verify task that releases", tagsWith("verify-tasks", "release-tags\nledger")},
	})

	taskfile, script := read(t, "Taskfile.yml"), read(t, releaseScript)
	if p := releaseTaskProblems(taskfile, script); len(p) != 0 {
		t.Fatalf("%s: %s", releaseScript, strings.Join(p, "; "))
	}
	for name, p := range map[string][2]string{
		"the task runs another script":    {"sh gate/release-tags.sh", "sh gate/release-plants.sh"},
		"a failure ignored":               {"sh gate/release-tags.sh \"$PLUGIN_LIST\" \"$EXPECT_LIST\"\n        timeout", "sh gate/release-tags.sh \"$PLUGIN_LIST\" \"$EXPECT_LIST\"\n        ignore_error: true\n        timeout"},
		"the digests not handed on":       {"sh gate/release-tags.sh \"$PLUGIN_LIST\" \"$EXPECT_LIST\"", "sh gate/release-tags.sh \"$PLUGIN_LIST\""},
		"the digests not compared":        {`[ -z "$differs" ] || red`, `true || red`},
		"no plan before the tags":         {`sh gate/release.sh plan "$tag"`, `true "$tag"`},
		"a tag pushed by the script":      {`done < "$plans"`, "git push origin --tags\ndone < \"$plans\""},
		"a token read by the script":      {`red() {`, `GH_TOKEN="${GITHUB_TOKEN:-}"; red() {`},
		"the tag made before every plan":  {"for dir in plugins/*/*/; do", "git tag -a x/v1.0.0 -m x\nfor dir in plugins/*/*/; do"},
		"the ledger line not recorded":    {`>> RELEASES`, `>> /dev/null`},
		"the tag not annotated":           {`git tag -a "$tag"`, `git tag "$tag"`},
		"a bundle with a line released":   {`$1 == t { found = 1 }`, `$1 == t { found = 0 }`},
		"a tag origin holds released too": {`[ -z "$seen" ] || continue`, `true`},
	} {
		tf, sc := taskfile, script
		if strings.HasPrefix(p[0], "sh gate/release-tags.sh") {
			if n := strings.Count(tf, p[0]); n != 1 {
				t.Fatalf("plant %q: its text is in Taskfile.yml %d times, not once", name, n)
			}
			tf = strings.Replace(tf, p[0], p[1], 1)
		} else {
			if n := strings.Count(sc, p[0]); n != 1 {
				t.Fatalf("plant %q: its text is in %s %d times, not once", name, releaseScript, n)
			}
			sc = strings.Replace(sc, p[0], p[1], 1)
		}
		if len(releaseTaskProblems(tf, sc)) == 0 {
			t.Errorf("plant %q: the release task judged sound", name)
		}
	}
}

// listInEnv is whether the task hands PLUGIN to its command through the environment.
func listInEnv(task map[string]any) bool {
	env, _ := task["env"].(map[string]any)
	return env["PLUGIN_LIST"] == listTemplate
}

// expectInEnv is whether the task hands EXPECT to its command through the environment.
func expectInEnv(task map[string]any) bool {
	env, _ := task["env"].(map[string]any)
	return env["EXPECT_LIST"] == expectTemplate
}

// releaseTaskProblems is what is wrong with the Taskfile's release-tags task and the script it runs: one
// command, which runs the script and ignores no failure, and a script that makes no tag before every plan,
// pushes nothing, reads no token, tags annotated, records each line in RELEASES, and skips a bundle the ledger
// or origin already has.
func releaseTaskProblems(taskfile, script string) []string {
	var out []string
	var f struct {
		Tasks map[string]map[string]any `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(taskfile), &f); err != nil {
		return []string{err.Error()}
	}
	cmds, _ := f.Tasks[releaseTask]["cmds"].([]any)
	if len(cmds) != 1 {
		return append(out, "the "+releaseTask+" task is not one command")
	}
	if m, ok := cmds[0].(map[string]any); !ok || m["cmd"] != "sh "+releaseScript+` "$PLUGIN_LIST" "$EXPECT_LIST"` || m["ignore_error"] != nil || !listInEnv(f.Tasks[releaseTask]) || !expectInEnv(f.Tasks[releaseTask]) {
		out = append(out, fmt.Sprintf("the command is %v, not sh %s alone with no failure ignored", cmds[0], releaseScript))
	}
	for _, bad := range []string{"git push", " push ", "GH_TOKEN", "GITHUB_TOKEN", "x-access-token", "http.extraheader"} {
		if strings.Contains(script, bad) {
			out = append(out, fmt.Sprintf("the script holds %q: tag-push.yml pushes, with the token", bad))
		}
	}
	plan, tag := strings.Index(script, `sh gate/release.sh plan "$tag"`), strings.Index(script, "git tag ")
	switch {
	case plan < 0:
		out = append(out, "the script runs no release.sh plan")
	case tag < 0:
		out = append(out, "the script makes no tag")
	case plan > tag:
		out = append(out, "a tag is made before the plans")
	}
	if compare := strings.Index(script, `[ -z "$differs" ] || red`); compare < plan || compare > tag {
		out = append(out, "the planned digests are not held to the expected ones between the plans and the first tag")
	}
	if strings.Count(script, "git tag ") != 1 || !strings.Contains(script, `git tag -a "$tag"`) {
		out = append(out, "the script's one tag is not annotated, made from the plan's list")
	}
	if !strings.Contains(script, ">> RELEASES") {
		out = append(out, "the script records no ledger line in "+releaseRecords)
	}
	if !strings.Contains(script, `$1 == t { found = 1 }`) || !strings.Contains(script, `[ -z "$seen" ] || continue`) {
		out = append(out, "the script does not skip a bundle the ledger or origin has")
	}
	return out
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
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"proof", "release-verdict", "tags"}) {
		return append(out, fmt.Sprintf("holds the jobs %v, not proof, tags and release-verdict", keys))
	}
	out = append(out, releaseInputProblems(w)...)
	out = append(out, releaseProofProblems(w.Jobs["proof"], callers)...)
	out = append(out, releaseTagsProblems(w.Jobs["tags"])...)
	return append(out, releaseVerdictProblems(w.Jobs["release-verdict"])...)
}

// releaseVerdictProblems is what is wrong with the verdict job: it always runs, reads both jobs' results, and
// lets neither be skipped.
func releaseVerdictProblems(j *callerJob) []string {
	var out []string
	if got := conditions(j.If); !slices.Equal(got, []string{"always()"}) {
		out = append(out, fmt.Sprintf("the verdict job's if is %q, not always()", j.If))
	}
	if got := needsOf(j.Needs); !slices.Equal(got, []string{"proof", "tags"}) {
		out = append(out, fmt.Sprintf("the verdict job needs %v, not proof and tags", got))
	}
	if j.COE != nil || j.Uses != "" || len(j.Env) != 0 || len(j.Permissions) != 0 {
		out = append(out, "the verdict job sets more than when it runs, what it needs and its one step")
	}
	if len(j.Steps) != 1 || !strings.HasPrefix(j.Steps[0].Uses, releaseVerdict) {
		return append(out, "the verdict job is not one step of "+releaseVerdict)
	}
	if s := j.Steps[0]; s.If != "" || s.COE != nil {
		out = append(out, "the verdict's step has an if: or continue-on-error:, so its red could be skipped or passed")
	}
	if with := j.Steps[0].With; len(with) != 1 || with["needs"] != "${{ toJSON(needs) }}" {
		out = append(out, fmt.Sprintf("the verdict's settings are %v, not the needs alone: no job of a release may be skipped", with))
	}
	return out
}

// releaseProofProblems is what is wrong with the proof job: its call, its token and its settings.
func releaseProofProblems(j *callerJob, callers []string) []string {
	var out []string
	if j.Uses != releaseProofCall+"main" {
		out = append(out, fmt.Sprintf("the proof job calls %q, not %smain", j.Uses, releaseProofCall))
	}
	if got := conditions(j.If); !slices.Equal(got, conditions(releaseNamed)) {
		out = append(out, "the proof job's if is "+j.If+", not "+releaseNamed)
	}
	if !maps.Equal(j.Permissions, map[string]string{"contents": "read", "actions": "read"}) {
		out = append(out, fmt.Sprintf("the proof job's token is %v, not contents: read and actions: read alone", j.Permissions))
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if !slices.Contains(releaseProofSettings, k) {
			out = append(out, "the proof job sets "+k+", which release.yml may not")
		}
	}
	if got := j.With["batch-branch"]; got != drainBranches {
		out = append(out, fmt.Sprintf("the proof job's batch-branch is %v, not %s: a drain's run is the one that tests main's whole tree", got, drainBranches))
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

// releaseTagsProblems is what is wrong with the tags job: when it runs, its token, and its call of tag-push.yml.
func releaseTagsProblems(j *callerJob) []string {
	var out []string
	if got := conditions(j.If); !slices.Equal(got, releaseConditions) {
		out = append(out, fmt.Sprintf("the tags job's if is %q, not main once the proof says proved", j.If))
	}
	if got := needsOf(j.Needs); !slices.Equal(got, []string{"proof"}) {
		out = append(out, fmt.Sprintf("the tags job needs %v, not the proof alone", got))
	}
	if j.COE != nil {
		out = append(out, fmt.Sprint("the tags job sets continue-on-error: ", j.COE))
	}
	if !maps.Equal(j.Permissions, map[string]string{"contents": "write", "pull-requests": "write"}) {
		out = append(out, fmt.Sprintf("the tags job's token is %v, not contents: write and pull-requests: write alone", j.Permissions))
	}
	if j.Uses != tagPushCall+"main" {
		out = append(out, fmt.Sprintf("the tags job calls %q, not %smain", j.Uses, tagPushCall))
	}
	if len(j.Steps) != 0 || len(j.Env) != 0 || j.Secrets != nil {
		out = append(out, "the tags job is a call and nothing else: no step, no env:, no secret")
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if !slices.Contains([]string{"tasks", "records", "pr-title", "task-vars", "verify-tasks"}, k) {
			out = append(out, "the tags job sets "+k+", which release.yml does not: the run's own commit is the source")
		}
	}
	for k, want := range map[string]string{"tasks": releaseTask, "records": releaseRecords, "task-vars": releaseVars, "verify-tasks": releaseVerify} {
		if got := strings.TrimSpace(fmt.Sprint(j.With[k])); got != want {
			out = append(out, fmt.Sprintf("the tags job's %s is %q, not %q", k, got, want))
		}
	}
	if s, _ := j.With["pr-title"].(string); strings.TrimSpace(s) == "" {
		out = append(out, "the tags job has no pr-title, which tag-push.yml requires with records")
	}
	return out
}

// releaseVerifyProblems is what is wrong with the Taskfile's release-verify task and the script it runs: one
// command that runs the script, and a script that rebuilds a tag with release.sh tagged, only for a tag the
// clone holds that RELEASES has no line for, and that pushes nothing and reads no token.
func releaseVerifyProblems(taskfile, script string) []string {
	var out []string
	var f struct {
		Tasks map[string]map[string]any `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(taskfile), &f); err != nil {
		return []string{err.Error()}
	}
	cmds, _ := f.Tasks["release-verify"]["cmds"].([]any)
	if len(cmds) != 1 {
		return []string{"the release-verify task is not one command"}
	}
	if m, ok := cmds[0].(map[string]any); !ok || m["cmd"] != "sh "+verifyScript+` "$PLUGIN_LIST"` || m["ignore_error"] != nil || !listInEnv(f.Tasks["release-verify"]) {
		out = append(out, fmt.Sprintf("the command is %v, not sh %s alone with no failure ignored", cmds[0], verifyScript))
	}
	for _, bad := range []string{"git push", " push ", "git tag ", "GH_TOKEN", "GITHUB_TOKEN", "x-access-token", ">> RELEASES"} {
		if strings.Contains(script, bad) {
			out = append(out, fmt.Sprintf("the script holds %q: it only reads", bad))
		}
	}
	for _, want := range []string{`sh gate/release.sh tagged "$tag" || red`, `$1 == t { found = 1 }`, `refs/tags/$tag" >/dev/null || continue`, `[ "$n" -gt 0 ] || red`} {
		if !strings.Contains(script, want) {
			out = append(out, fmt.Sprintf("the script lacks %q", want))
		}
	}
	return out
}

// TestTheReleaseVerifyRebuildsEachPushedTag holds release-verify to its comment: it rebuilds, with release.sh
// tagged, each tag the clone holds that RELEASES has no line for, and a run that rebuilt none is red. Each
// plant breaks one of those and must be judged unsound.
func TestTheReleaseVerifyRebuildsEachPushedTag(t *testing.T) {
	t.Parallel()
	taskfile, script := read(t, "Taskfile.yml"), read(t, verifyScript)
	if p := releaseVerifyProblems(taskfile, script); len(p) != 0 {
		t.Fatalf("%s: %s", verifyScript, strings.Join(p, "; "))
	}
	for name, p := range map[string][2]string{
		"no rebuild":                 {`sh gate/release.sh tagged "$tag" || red "the rebuild of $tag is red"`, `true`},
		"a failed rebuild ignored":   {`sh gate/release.sh tagged "$tag" || red "the rebuild of $tag is red"`, `sh gate/release.sh tagged "$tag" || true`},
		"a recorded tag rebuilt":     {`$1 == t { found = 1 }`, `$1 == t { found = 0 }`},
		"a tag the clone lacks":      {`refs/tags/$tag" >/dev/null || continue`, `refs/tags/$tag" >/dev/null || true`},
		"nothing rebuilt passes":     {`[ "$n" -gt 0 ] || red`, `true`},
		"a tag pushed by the script": {`n=$((n + 1))`, "git push origin --tags\n  n=$((n + 1))"},
		"a ledger line written":      {`n=$((n + 1))`, "echo x >> RELEASES\n  n=$((n + 1))"},
	} {
		if n := strings.Count(script, p[0]); n != 1 {
			t.Fatalf("plant %q: its text is in %s %d times, not once", name, verifyScript, n)
		}
		if len(releaseVerifyProblems(taskfile, strings.Replace(script, p[0], p[1], 1))) == 0 {
			t.Errorf("plant %q: the verify script judged sound", name)
		}
	}
	if len(releaseVerifyProblems(strings.Replace(taskfile, "sh "+verifyScript, "sh gate/release-plants.sh", 1), script)) == 0 {
		t.Errorf("plant %q: the verify task judged sound", "another script")
	}
}
