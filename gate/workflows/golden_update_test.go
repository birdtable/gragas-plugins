// Package workflows holds the repository's workflows to the rules a test can read from their text.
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

// root is the repository's top folder, two above this module's.
var root = filepath.Join("..", "..")

// goldenUpdateFile is the one workflow that names -update: a person dispatches it, and
// it calls birdtable/ci's go-golden-update.yml, which writes the case answers of one plugin's tests and uploads
// them for that person to read and commit.
const goldenUpdateFile = ".github/workflows/golden-update.yml"

// goldenUpdateCall is the shared workflow golden-update.yml calls. What its steps do (refuse a branch that is
// not a plain name, read the branch's one head on this repository, check out that commit with no credential,
// refuse a symlink in the artifact, push nothing) is birdtable/ci's, held by its own tests; this repository holds
// what its caller passes it.
const goldenUpdateCall = "birdtable/ci/.github/workflows/go-golden-update.yml@"

// The settings the caller passes: the three dispatch inputs' and the workspace's two.
const (
	goldenUpdateBranch  = "${{ inputs.branch }}"
	goldenUpdatePattern = "${{ inputs.pattern }}"
	goldenUpdatePackage = "${{ inputs.plugin == 'wasm' && './gate/wasm' || format('./plugins/{0}', inputs.plugin) }}"
)

var goldenUpdateSettings = []string{"branch", "go-version-file", "own-module", "package", "pattern"}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTheGoldenUpdateWorkflowPushesNothing: golden-update.yml runs by dispatch alone, its token reads the
// repository and writes nothing to it, and its one job calls birdtable/ci's go-golden-update.yml at @main
// with no step, no secret and no setting of its own beyond the branch, the pattern, the package
// built from the plugin input alone (gate/wasm for `wasm`, which no plugin folder may then be named), and the workspace's go.work and own module; it passes -update to go
// test through that call, and no other workflow passes it, since no gate does. The branch is the caller's
// input, passed whole to the shared workflow, which refuses a name that is not a plain branch's and checks
// out the commit it resolves on this repository alone. Risk: a workflow that rewrites the case answers and
// commits them, so a gate passes the answers it just wrote, or that runs a branch's code with a token that
// writes. Planted failures: each is judged unsound.
func TestTheGoldenUpdateWorkflowPushesNothing(t *testing.T) {
	t.Parallel()
	with := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "update").With[k] = v }
	}
	holdsCaller(t, goldenUpdateFile, goldenUpdateProblems, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"a pull request runs it", func(t *testing.T, w *callerWorkflow) { w.On["pull_request"] = nil }},
		{"the workflow's token writes contents", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the token gains another permission", func(t *testing.T, w *callerWorkflow) { w.Permissions["pull-requests"] = "write" }},
		{"the job's token writes contents", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "update").Permissions = map[string]string{"contents": "write"}
		}},
		{"no update job", func(t *testing.T, w *callerWorkflow) { delete(w.Jobs, "update") }},
		{"a second job", func(t *testing.T, w *callerWorkflow) { w.Jobs["extra"] = &callerJob{} }},
		{"the call by another branch", func(t *testing.T, w *callerWorkflow) { job(t, w, "update").Uses = goldenUpdateCall + "dev" }},
		{"another shared workflow", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "update")
			j.Uses = strings.Replace(j.Uses, "go-golden-update.yml", "go-lib.yml", 1)
		}},
		{"a step of its own", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "update").Steps = []callerStep{{Run: "git push origin HEAD"}}
		}},
		{"an env of its own", func(t *testing.T, w *callerWorkflow) { job(t, w, "update").Env = map[string]any{"X": "1"} }},
		{"a secret passed", func(t *testing.T, w *callerWorkflow) { job(t, w, "update").Secrets = "inherit" }},
		{"the call skipped by an if", func(t *testing.T, w *callerWorkflow) { job(t, w, "update").If = "false" }},
		{"a prepare script", with("prepare", "gate/ci-prepare.sh")},
		{"a setting the call is not given here", with("timeout-minutes", 5)},
		{"the branch from another input", with("branch", "${{ inputs.pattern }}")},
		{"the branch fixed", with("branch", "main")},
		{"the pattern from another input", with("pattern", "${{ inputs.branch }}")},
		{"the package from the pattern", with("package", "${{ inputs.pattern }}")},
		{"every package", with("package", "./...")},
		{"wasm pointing at another folder", with("package", strings.Replace(goldenUpdatePackage, "./gate/wasm", "./gate/record", 1))},
		{"the package pasted whole from the plugin", with("package", "${{ inputs.plugin }}")},
		{"no module of its own", with("own-module", false)},
		{"no workspace", with("go-version-file", "go.mod")},
	})
	if _, err := os.Lstat(filepath.Join(root, "plugins", "wasm")); !os.IsNotExist(err) {
		t.Errorf("plugins/wasm is there (%v): golden-update.yml reads the plugin `wasm` as gate/wasm", err)
	}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		// A caller's comment may name the flag; only a line that is not a comment passes it.
		var code []string
		for _, l := range strings.Split(read(t, name), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(l), "#") {
				code = append(code, l)
			}
		}
		if name != goldenUpdateFile && strings.Contains(strings.Join(code, "\n"), "-update") {
			t.Errorf("%s names -update: only %s, which no gate runs, may", name, goldenUpdateFile)
		}
	}
}

// goldenUpdateProblems is what is wrong with golden-update.yml, the parsed form.
func goldenUpdateProblems(w callerWorkflow) []string {
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not by dispatch alone")
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, fmt.Sprintf("the workflow's permissions are %v, not contents: read alone", w.Permissions))
	}
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"update"}) {
		return append(out, fmt.Sprintf("it holds the jobs %v, not update alone", keys))
	}
	j := w.Jobs["update"]
	if j.Uses != goldenUpdateCall+"main" {
		out = append(out, fmt.Sprintf("the update job calls %q, not %smain", j.Uses, goldenUpdateCall))
	}
	if j.If != "" || len(j.Steps) != 0 || len(j.Env) != 0 || j.Secrets != nil {
		out = append(out, "the update job is a call and nothing else: no if:, no step, no env:, no secret")
	}
	if len(j.Permissions) != 0 && (len(j.Permissions) != 1 || j.Permissions["contents"] != "read") {
		out = append(out, fmt.Sprintf("the update job's permissions are %v, not contents: read alone", j.Permissions))
	}
	for _, k := range slices.Sorted(maps.Keys(j.With)) {
		if !slices.Contains(goldenUpdateSettings, k) {
			out = append(out, "the update job sets "+k+", which golden-update.yml does not")
		}
	}
	for k, want := range map[string]string{"branch": goldenUpdateBranch, "pattern": goldenUpdatePattern, "package": goldenUpdatePackage, "go-version-file": "go.work"} {
		if j.With[k] != want {
			out = append(out, fmt.Sprintf("the update job's %s is %v, not %s", k, j.With[k], want))
		}
	}
	if j.With["own-module"] != true && j.With["own-module"] != "true" {
		out = append(out, fmt.Sprintf("the update job's own-module is %v, not true: a plugin's tests run in its own module", j.With["own-module"]))
	}
	return out
}
