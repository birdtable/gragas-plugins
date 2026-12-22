package workflows

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The shared workflows of birdtable/ci that this repository calls: go-lib.yml from test.yml, on the pull requests
// and merge queue runs birdtable/ci's test caller names, and go-release-proof.yml from release.yml, before it tags anything. A caller here
// holds only its with: and reads only the call's outputs. What the jobs inside the call do is birdtable/ci's,
// held by its own tests.
const (
	goLibCall        = "birdtable/ci/.github/workflows/go-lib.yml@"
	releaseProofCall = "birdtable/ci/.github/workflows/go-release-proof.yml@"
	verdictAction    = "birdtable/ci/actions/verdict@"
	// prepareScript is the set-up go-lib.yml runs before each job that runs the tests: it places the pinned
	// ast-grep, which the ast-grep plugin's test runs.
	prepareScript = "gate/ci-prepare.sh"
	// verdictNeeds hands the verdict every job's result.
	verdictNeeds = "${{ toJSON(needs) }}"
	// ciIf and verdictIf are the two if: lines of birdtable/ci's test caller (actions/verdict/test-caller.yml): the call
	// runs on the merge queue, on a pull request labelled ci:full and on a drain-* pull request marked ready, and never
	// on a push; the verdict reads every run but a push's. own-ci is red on a test caller with another.
	ciIf      = "${{ !github.event.repository.private && (github.event_name == 'merge_group' || github.event_name == 'pull_request' && (contains(github.event.pull_request.labels.*.name, 'ci:full') || startsWith(github.head_ref, 'drain-') && github.event.pull_request.draft != true && github.event.action != 'synchronize')) }}"
	verdictIf = "${{ !github.event.repository.private && always() && github.event_name != 'push' }}"
	// verdictCallSkipped is the verdict's call-skipped: true exactly where the call is meant to skip, a builder's pull request
	// without ci:full and a draft drain. It is not ciIf negated: a ready drain pushed to without ci:full skips the call too,
	// and there the skip must be red, so its synchronize event is not in this condition.
	verdictCallSkipped = "${{ !(github.event_name == 'merge_group' || github.event_name == 'pull_request' && (contains(github.event.pull_request.labels.*.name, 'ci:full') || startsWith(github.head_ref, 'drain-') && github.event.pull_request.draft != true)) }}"
)

// mainCalls are the shared workflows of birdtable/ci that are called at @main and at no other ref.
var mainCalls = []string{
	"birdtable/ci/.github/workflows/content.yml",
	"birdtable/ci/.github/workflows/go-golden-update.yml",
	"birdtable/ci/.github/workflows/go-lib.yml",
	"birdtable/ci/.github/workflows/go-nightly.yml",
	"birdtable/ci/.github/workflows/go-release-proof.yml",
	"birdtable/ci/.github/workflows/public-text.yml",
	"birdtable/ci/.github/workflows/tag-push.yml",
}

// commitCalls are birdtable/ci's actions, which stay at a full commit as every other owner's uses do: the
// repository's setting that requires a full commit refuses an action at a branch, and not a reusable workflow.
var commitCalls = []string{
	"birdtable/ci/actions/nightly-report",
	"birdtable/ci/actions/verdict",
}

// soundUse is true for a mainCalls workflow at @main, and for anything else pinned by a full commit.
func soundUse(use string) bool {
	if name, ref, _ := strings.Cut(use, "@"); slices.Contains(mainCalls, name) {
		return ref == "main"
	}
	return pinnedUse.MatchString(use)
}

// pinnedUse is a uses: pinned by a full commit: <owner>/<repo>, an optional path, and @ with 40 hex digits.
// A branch, a tag, a short sha, a local path and a docker image are refused.
var pinnedUse = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*@[0-9a-f]{40}$`)

// fullPin is a commit pin as a workflow's text writes it.
var fullPin = regexp.MustCompile(`@[0-9a-f]{40}`)

type callerStep struct {
	Name string         `yaml:"name"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
	Env  map[string]any `yaml:"env"`
	Run  string         `yaml:"run"`
	If   string         `yaml:"if"`
	COE  any            `yaml:"continue-on-error"`
}

type callerJob struct {
	If          string            `yaml:"if"`
	Needs       any               `yaml:"needs"`
	Uses        string            `yaml:"uses"`
	With        map[string]any    `yaml:"with"`
	Permissions map[string]string `yaml:"permissions"`
	COE         any               `yaml:"continue-on-error"`
	Env         map[string]any    `yaml:"env"`
	Secrets     any               `yaml:"secrets"`
	Steps       []callerStep      `yaml:"steps"`
}

type callerWorkflow struct {
	On          map[string]any        `yaml:"on"`
	Permissions map[string]string     `yaml:"permissions"`
	Jobs        map[string]*callerJob `yaml:"jobs"`
}

// parseCaller is the workflow text as a caller's fields. A field of another shape (a permissions string, a
// job that is not a mapping) is an error.
func parseCaller(text string) (callerWorkflow, error) {
	var w callerWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return w, err
	}
	for name, j := range w.Jobs {
		if j == nil {
			return w, fmt.Errorf("job %s is empty", name)
		}
	}
	return w, nil
}

// callerPlant is one change to a parsed workflow that its check must judge unsound.
type callerPlant struct {
	name  string
	plant func(t *testing.T, w *callerWorkflow)
}

// holdsCaller checks the tree's file, which must be sound, then each plant on a fresh parse of it, which
// must not be. The plants change the parsed fields, not the text, so they hold whatever the file's layout.
func holdsCaller(t *testing.T, rel string, check func(callerWorkflow) []string, plants []callerPlant) {
	t.Helper()
	text := read(t, rel)
	w, err := parseCaller(text)
	if err != nil {
		t.Fatalf("%s does not parse: %v", rel, err)
	}
	if p := check(w); len(p) != 0 {
		t.Fatalf("%s: %s", rel, strings.Join(p, "; "))
	}
	for _, p := range plants {
		w, _ := parseCaller(text)
		p.plant(t, &w)
		if len(check(w)) == 0 {
			t.Errorf("plant %q: %s judged sound", p.name, rel)
		}
	}
}

// job is the parsed workflow's job by its id; a plant on a job the file lacks fails the test.
func job(t *testing.T, w *callerWorkflow, id string) *callerJob {
	t.Helper()
	j, ok := w.Jobs[id]
	if !ok {
		t.Fatalf("the workflow has no job %s to plant in", id)
	}
	return j
}

// conditions is an if: as its && terms, spaces and the ${{ }} wrapper dropped.
func conditions(cond string) []string {
	s := strings.TrimSpace(cond)
	if strings.HasPrefix(s, "${{") && strings.HasSuffix(s, "}}") {
		s = s[3 : len(s)-2]
	}
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return nil
	}
	terms := strings.Split(s, "&&")
	slices.Sort(terms)
	return terms
}

// needsOf is a needs: value as a sorted list of job ids.
func needsOf(v any) []string {
	var out []string
	switch n := v.(type) {
	case string:
		out = []string{n}
	case []any:
		for _, e := range n {
			out = append(out, fmt.Sprint(e))
		}
	}
	slices.Sort(out)
	return out
}

// jsonList is a with: value that must be a JSON list of strings.
func jsonList(v any) ([]string, error) {
	s, ok := v.(string)
	if !ok {
		return nil, fmt.Errorf("%v is not a string holding a JSON list", v)
	}
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("%q is not a JSON list of strings: %v", s, err)
	}
	return out, nil
}

// goWorkModules is the folder of each module go.work uses, as go-lib.yml's modules setting writes it.
func goWorkModules(t *testing.T) []string {
	t.Helper()
	var out []string
	in := false
	for _, l := range strings.Split(strings.ReplaceAll(read(t, "go.work"), "\r\n", "\n"), "\n") {
		s := strings.TrimSpace(l)
		switch {
		case s == "use (":
			in = true
		case in && s == ")":
			in = false
		case in && s != "" && !strings.HasPrefix(s, "//"):
			out = append(out, path.Clean(s))
		}
	}
	if len(out) == 0 {
		t.Fatal("go.work uses no module")
	}
	slices.Sort(out)
	return out
}

// usesProblems is each uses: of the workflow, a job's call or a step's action, that soundUse refuses.
func usesProblems(w callerWorkflow) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		j := w.Jobs[name]
		if j.Uses != "" && !soundUse(j.Uses) {
			out = append(out, fmt.Sprintf("job %s calls %s, at the wrong ref", name, j.Uses))
		}
		for _, s := range j.Steps {
			if s.Uses != "" && !soundUse(s.Uses) {
				out = append(out, fmt.Sprintf("job %s uses %s, at the wrong ref", name, s.Uses))
			}
		}
	}
	return out
}

// TestEveryUseIsPinnedByCommit holds every workflow's uses:, each job that calls a shared workflow and each
// step's action, to a full commit, so what runs is what a pull request reviewed; the mainCalls alone run at
// @main. Risk: a shared workflow or action moved under the repository by a branch or a tag. Plants, in each
// file that pins: the first pin made a branch, a tag and a short sha; in each that calls at @main: that call
// made a tag, another branch and a commit.
func TestEveryUseIsPinnedByCommit(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		text := read(t, name)
		w, err := parseCaller(text)
		if err != nil {
			t.Errorf("%s does not parse: %v", name, err)
			continue
		}
		if p := usesProblems(w); len(p) != 0 {
			t.Errorf("%s: %s", name, strings.Join(p, "; "))
		}
		plant := func(from string, to ...string) {
			for _, repl := range to {
				planted, err := parseCaller(strings.Replace(text, from, repl, 1))
				if err != nil {
					t.Errorf("%s with %s: %v", name, repl, err)
					continue
				}
				if len(usesProblems(planted)) == 0 {
					t.Errorf("plant %s in %s: judged sound", repl, name)
				}
			}
		}
		if pin := fullPin.FindString(text); pin != "" {
			plant(pin, "@main", "@v7", pin[:13])
		}
		if strings.Contains(text, ".yml@main\n") {
			plant(".yml@main\n", ".yml@v1\n", ".yml@dev\n", ".yml@"+strings.Repeat("a", 40)+"\n")
		}
	}
}

// TestEachUseHasItsRef holds soundUse to its two lists: a mainCalls workflow is sound at @main alone, a commitCalls
// use and anything else at a full commit alone. Risk: a writing action or another owner's runs at a moving branch.
func TestEachUseHasItsRef(t *testing.T) {
	t.Parallel()
	sha := strings.Repeat("a", 40)
	check := func(use string, sound bool) {
		if soundUse(use) != sound {
			t.Errorf("%s: judged sound: %v, want %v", use, !sound, sound)
		}
	}
	for _, name := range mainCalls {
		check(name+"@main", true)
		check(name+"@v1", false)
		check(name+"@"+sha, false)
	}
	for _, name := range commitCalls {
		check(name+"@"+sha, true)
		check(name+"@main", false)
	}
	check("actions/checkout@main", false)
	check("birdtable/other/.github/workflows/go-lib.yml@main", false)
	check("birdtable/ci/.github/workflows/go-release.yml@main", false)
}

// testCallerProblems is what is wrong with test.yml's call of go-lib.yml and with its verdict job.
func testCallerProblems(w callerWorkflow) []string {
	var out []string
	ci, ok := w.Jobs["ci"]
	if !ok {
		return []string{"test.yml has no ci job calling go-lib.yml"}
	}
	if ci.Uses != goLibCall+"main" {
		out = append(out, fmt.Sprintf("the ci job calls %q, not %smain", ci.Uses, goLibCall))
	}
	if ci.If != ciIf {
		out = append(out, "the ci job's if: is "+ci.If+", not birdtable/ci's test caller's")
	}
	if _, ok := ci.With["modules"]; ok {
		out = append(out, "the ci job lists its modules: it takes them from go.work by modules-from, so no list is kept equal to the tree")
	}
	if ci.With["modules-from"] != "go.work" {
		out = append(out, fmt.Sprintf("the ci job's modules-from is %v, not go.work", ci.With["modules-from"]))
	}
	if ci.With["prepare"] != prepareScript {
		out = append(out, fmt.Sprintf("the ci job's prepare is %v, not %s, which places the pinned ast-grep", ci.With["prepare"], prepareScript))
	}
	if got := ci.With["batch-branch"]; got != drainBranches {
		out = append(out, fmt.Sprintf("the ci job's batch-branch is %v, not %s: a drain's green run would name no tree, and a release would find no proof", got, drainBranches))
	}
	for _, k := range []string{"target-repository", "target-ref", "proof-from-label"} {
		if _, ok := ci.With[k]; ok {
			out = append(out, "the ci job sets "+k+", which only birdtable/ci's own canary may")
		}
	}
	var verdicts []string
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		for _, s := range w.Jobs[name].Steps {
			if strings.HasPrefix(s.Uses, verdictAction) {
				verdicts = append(verdicts, name)
			}
		}
	}
	if len(verdicts) != 1 {
		return append(out, fmt.Sprintf("test.yml runs the verdict action in the jobs %v, not in one", verdicts))
	}
	name := verdicts[0]
	v := w.Jobs[name]
	if v.If != verdictIf {
		out = append(out, "the verdict job's if is "+v.If+", not birdtable/ci's test caller's, which reads every run but a push's: a red job would skip the verdict")
	}
	if v.COE != nil {
		out = append(out, fmt.Sprint("the verdict job sets continue-on-error: ", v.COE))
	}
	var others []string
	for id := range w.Jobs {
		if id != name {
			others = append(others, id)
		}
	}
	slices.Sort(others)
	if got := needsOf(v.Needs); !slices.Equal(got, others) {
		out = append(out, fmt.Sprintf("the verdict job needs %v, not every other job, %v", got, others))
	}
	if len(v.Steps) != 1 {
		return append(out, fmt.Sprintf("the verdict job has %d steps, not the verdict action alone", len(v.Steps)))
	}
	if s := v.Steps[0]; s.If != "" || s.COE != nil {
		out = append(out, "the verdict's step has an if: or continue-on-error:, so its red could be skipped or passed")
	}
	with := v.Steps[0].With
	if with["needs"] != verdictNeeds {
		out = append(out, fmt.Sprintf("the verdict is given needs %v, not %s", with["needs"], verdictNeeds))
	}
	if with["proof"] != true && with["proof"] != "true" {
		out = append(out, fmt.Sprintf("the verdict's proof is %v, not true: no run would name its tree for a release", with["proof"]))
	}
	if with["own-ci"] != true && with["own-ci"] != "true" {
		out = append(out, fmt.Sprintf("the verdict's own-ci is %v, not true: nothing would check that the workflows are birdtable/ci's callers", with["own-ci"]))
	}
	if with["call-skipped"] != verdictCallSkipped {
		out = append(out, fmt.Sprintf("the verdict's call-skipped is %v, not %s: a builder's pull request, whose call is meant to skip, would be red, or a ready drain's skipped call green", with["call-skipped"], verdictCallSkipped))
	}
	for _, k := range slices.Sorted(maps.Keys(with)) {
		if k != "needs" && k != "proof" && k != "own-ci" && k != "call-skipped" {
			out = append(out, "the verdict is given "+k+", which can only pass more")
		}
	}
	return out
}

// TestTheTestsCallTheSharedGoWorkflow holds test.yml's call of go-lib.yml to its with: (every module of
// go.work, the prepare script that places ast-grep, a drain's branch as the one batch, no canary setting) and its verdict to every job: always
// run, given every result, proving the tree, and letting no job skip. Risk: a module
// left untested, a red job read as green, or a run with no proof. Planted failures: each is judged unsound.
func TestTheTestsCallTheSharedGoWorkflow(t *testing.T) {
	t.Parallel()
	check := testCallerProblems
	verdictJob := func(t *testing.T, w *callerWorkflow) *callerJob {
		for _, j := range w.Jobs {
			for _, s := range j.Steps {
				if strings.HasPrefix(s.Uses, verdictAction) {
					return j
				}
			}
		}
		t.Fatal("no verdict job to plant in")
		return nil
	}
	setWith := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).Steps[0].With[k] = v }
	}
	holdsCaller(t, testFile, check, []callerPlant{
		{"go-lib by another branch", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").Uses = goLibCall + "dev" }},
		{"go-lib by a commit", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").Uses = goLibCall + strings.Repeat("a", 40) }},
		{"another shared workflow", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "ci")
			j.Uses = strings.Replace(j.Uses, "go-lib.yml", "go-nightly.yml", 1)
		}},
		{"the call skipped by an if", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").If = "github.event_name == 'pull_request'" }},
		{"a literal module list", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["modules"] = `["plugins/eslint"]` }},
		{"modules-from not go.work", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["modules-from"] = "plugins/*/go.mod" }},
		{"no modules-from", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "modules-from") }},
		{"no prepare", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "prepare") }},
		{"a drain's run names no tree", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "batch-branch") }},
		{"every pull request's run names its tree", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["batch-branch"] = "*" }},
		{"a canary's target", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "ci").With["target-repository"] = "birdtable/other"
		}},
		{"a label run names a proof", func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["proof-from-label"] = true }},
		{"the verdict skipped by a red job", func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).If = "always()" }},
		{"the verdict's step skipped by an if", func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).Steps[0].If = "success()" }},
		{"the verdict's step passes whatever", func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).Steps[0].COE = true }},
		{"the verdict passes whatever", func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).COE = true }},
		{"a job the verdict does not need", func(t *testing.T, w *callerWorkflow) { w.Jobs["extra"] = &callerJob{} }},
		{"the verdict needs nothing", func(t *testing.T, w *callerWorkflow) { verdictJob(t, w).Needs = nil }},
		{"the verdict is given no results", setWith("needs", "{}")},
		{"no proof", setWith("proof", false)},
		{"no own-ci", setWith("own-ci", false)},
		{"no call-skipped", func(t *testing.T, w *callerWorkflow) { delete(verdictJob(t, w).Steps[0].With, "call-skipped") }},
		{"every skipped call green", setWith("call-skipped", true)},
		{"the call-skipped of ciIf negated, which greens a ready drain's skipped push", setWith("call-skipped", "${{ !("+strings.TrimSuffix(strings.TrimPrefix(ciIf, "${{ "), " }}")+") }}")},
		{"ci may skip", setWith("may-skip", `["ci"]`)},
		{"a failure allowed", setWith("allowed-failures", `["ci"]`)},
		{"a second verdict", func(t *testing.T, w *callerWorkflow) {
			v := *verdictJob(t, w)
			w.Jobs["verdict-2"] = &v
		}},
		{"no verdict", func(t *testing.T, w *callerWorkflow) {
			for id, j := range w.Jobs {
				if len(j.Steps) == 1 && strings.HasPrefix(j.Steps[0].Uses, verdictAction) {
					delete(w.Jobs, id)
				}
			}
		}},
	})
}
