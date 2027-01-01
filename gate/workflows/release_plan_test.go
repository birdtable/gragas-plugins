package workflows

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

const (
	releasePlanFile   = ".github/workflows/release-plan.yml"
	releasePlanScript = "gate/release-plan-job.sh"
	refAgainstBase    = "birdtable/ci/.github/workflows/ref-against-base.yml@eeb3a86031759224322e1755caff9dff2558b907"
	// releasePlanCommand is one fixed text: bash runs it as it stands, so nothing a person types is in it.
	releasePlanCommand = "sh " + releasePlanScript
	releasePlanMarker  = "^release-plan: the plan follows$"
)

// releasePlanProblems is what is wrong with release-plan.yml: a person starts it, its token reads, and its one
// job hands the fixed command to the shared workflow, at the run's own commit.
func releasePlanProblems(w callerWorkflow) []string {
	var out []string
	if on := slices.Sorted(maps.Keys(w.On)); !slices.Equal(on, []string{"workflow_dispatch"}) {
		out = append(out, "it starts by "+strings.Join(on, ", ")+", not by workflow_dispatch alone")
	}
	if !maps.Equal(w.Permissions, map[string]string{"contents": "read"}) {
		out = append(out, "its token does not read the contents alone")
	}
	j := w.Jobs["plan"]
	if len(w.Jobs) != 1 || j == nil {
		return append(out, "it has not the one job plan")
	}
	if j.Uses != refAgainstBase {
		out = append(out, "the job does not call "+refAgainstBase)
	}
	if j.If != "" || j.Secrets != nil || len(j.Permissions) != 0 {
		out = append(out, "the job holds an if:, a secret or a permission of its own")
	}
	if keys := slices.Sorted(maps.Keys(j.With)); !slices.Equal(keys, []string{"command", "go-version-file", "marker", "title"}) {
		out = append(out, "the call sets "+strings.Join(keys, ", ")+": a ref or a base would plan another commit than the run's")
	}
	if j.With["command"] != releasePlanCommand {
		out = append(out, "the command is not the fixed text "+releasePlanCommand)
	}
	if j.With["marker"] != releasePlanMarker {
		out = append(out, "the marker is not "+releasePlanMarker)
	}
	return out
}

func TestTheReleasePlanWorkflowOnlyPlans(t *testing.T) {
	t.Parallel()
	with := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").With[k] = v }
	}
	holdsCaller(t, releasePlanFile, releasePlanProblems, []callerPlant{
		{"a push runs it", func(t *testing.T, w *callerWorkflow) { w.On["push"] = nil }},
		{"the token writes", func(t *testing.T, w *callerWorkflow) { w.Permissions["contents"] = "write" }},
		{"the name is pasted into the command", with("command", releasePlanCommand+" ${{ inputs.plugin }}")},
		{"another commit is planned", with("ref", "main")},
		{"it is skipped off main", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").If = "${{ github.ref == 'refs/heads/main' }}" }},
		{"another workflow is called", func(t *testing.T, w *callerWorkflow) { job(t, w, "plan").Uses = tagPushCall + "main" }},
	})
}

// planJob runs the job's script in the folder, with an event file that holds event (empty, no event file). The
// file lies beside the repository, in the test's own temporary folder.
func (r tagsRepo) planJob(t *testing.T, dir, event string) (string, error) {
	t.Helper()
	env := slices.DeleteFunc(slices.Clone(r.env), func(kv string) bool { return strings.HasPrefix(kv, "GITHUB_EVENT_PATH=") })
	if event != "" {
		beside := filepath.Dir(r.dir)
		gittest.Write(t, beside, map[string]string{"event.json": event})
		env = append(env, "GITHUB_EVENT_PATH="+filepath.Join(beside, "event.json"))
	}
	return r.sh(t, dir, env, releasePlanScript)
}

// TestTheReleasePlanJobPlansAndTagsNothing: the plugin named by the run's event file is planned, after the
// marker, and no tag is made and no line recorded; a name that is no plugin's folder, no name and no event
// file are red and run nothing.
func TestTheReleasePlanJobPlansAndTagsNothing(t *testing.T) {
	t.Parallel()
	r := newTagsRepo(t, "plugins/b/2.0.0/plugin.json")
	said, err := r.planJob(t, r.dir, `{"inputs":{"plugin":"b"}}`)
	marker := regexp.MustCompile("(?m)" + releasePlanMarker).FindStringIndex(said)
	line := "bundle: sha256:" + stubDigest("b/v2.0.0")
	if err != nil || marker == nil || !strings.Contains(said[marker[1]:], line) {
		t.Fatalf("a plan of b: %v, want the marker and then %q\n%s", err, line, said)
	}
	ledger, err := os.ReadFile(filepath.Join(r.dir, releaseRecords))
	if err != nil {
		t.Fatal(err)
	}
	if tags := r.git(t, r.dir, "tag", "--list"); tags != "" || string(ledger) != emptyLedger {
		t.Errorf("a plan left tags %q and the ledger %q", tags, ledger)
	}

	for name, event := range map[string]string{
		"a quote mark":  `{"inputs":{"plugin":"b'; : > ran; : '"}}`,
		"no such name":  `{"inputs":{"plugin":"none"}}`,
		"an empty name": `{"inputs":{"plugin":""}}`,
		"no inputs":     `{}`,
		"not JSON":      `b`,
		"no event file": "",
	} {
		said, err := r.planJob(t, r.dir, event)
		if _, statErr := os.Stat(filepath.Join(r.dir, "ran")); err == nil || statErr == nil || strings.Contains(said, "bundle: sha256:") {
			t.Errorf("%s: %v, the planted command ran %t, want a refusal and no plan\n%s", name, err, statErr == nil, said)
		}
	}
}

// TestTheReleasePlanJobUnshallows: the shared workflow checks out one commit, and gate/export.sh refuses a
// shallow clone, so the job fetches the history before it plans.
func TestTheReleasePlanJobUnshallows(t *testing.T) {
	t.Parallel()
	r := newTagsRepo(t, "plugins/b/2.0.0/plugin.json")
	gittest.Write(t, r.dir, map[string]string{"second": "a second commit\n"})
	gittest.Commit(t, r.dir, "a second commit")
	gittest.Push(t, r.dir, "origin", "HEAD:refs/heads/main")
	origin := r.git(t, r.dir, "remote", "get-url", "origin")
	if !strings.Contains(origin, "://") {
		origin = "file://" + filepath.ToSlash(origin)
	}
	shallow := filepath.Join(filepath.Dir(r.dir), "shallow")
	r.git(t, r.dir, "clone", "--quiet", "--depth", "1", "--branch", "main", origin, shallow)
	said, err := r.planJob(t, shallow, `{"inputs":{"plugin":"b"}}`)
	if got := r.git(t, shallow, "rev-parse", "--is-shallow-repository"); err != nil || got != "false" {
		t.Errorf("a shallow checkout: %v, shallow %s after the job\n%s", err, got, said)
	}
}
