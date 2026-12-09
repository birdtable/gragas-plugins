package workflows

import (
	"fmt"
	"strings"
	"testing"
)

// testFile is the workflow every pull request and every push runs: it calls go-lib.yml for the tests, and
// runs the plugins member as a job of its own.
const testFile = ".github/workflows/test.yml"

// The plugins member's two lines in the plugins job's script.
const (
	pluginsMemberLine = `env -u PLUGINS_RED GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins.sh .`
	pluginsPlantsLine = `env GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins-plants.sh`
)

// TestThePullRequestRunsThePluginsMemberHard: test.yml has a plugins job that runs on a pull request and
// runs gate/plugins.sh with the pinned Go and gragas and without PLUGINS_RED, so C6, C18 and the rest are
// held to every bundle in the pull request's own checks, whatever branch it comes from and whether or not
// its head went through a hard pre-push. The job may not be made to pass whatever the member says
// (continue-on-error), may not be skipped on a pull request, and may not set the switch that relaxes the
// member on a red/ push, in its own env or its steps'. Risk: a bundle with no case or no recording, red at
// the landing, green in the pull request. Planted failures: each is judged unsound. The plants change the
// parsed job, so they hold whatever the file's layout.
func TestThePullRequestRunsThePluginsMemberHard(t *testing.T) {
	t.Parallel()
	run := func(old, repl string) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { replaceRun(t, job(t, w, "plugins"), old, repl) }
	}
	holdsCaller(t, testFile, testPluginsProblems, []callerPlant{
		{"the job runs on a push alone", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plugins").If = "${{ github.event_name == 'push' }}"
		}},
		{"the job is left out", func(t *testing.T, w *callerWorkflow) {
			w.Jobs["plugins-moved"] = job(t, w, "plugins")
			delete(w.Jobs, "plugins")
		}},
		{"the member runs with the red switch", run(`env -u PLUGINS_RED GO_PIN="$go_pin"`, `env PLUGINS_RED=1 GO_PIN="$go_pin"`)},
		{"the member is run with the switch left to the caller", run(`env -u PLUGINS_RED GO_PIN="$go_pin"`, `env GO_PIN="$go_pin"`)},
		{"the job sets the switch", func(t *testing.T, w *callerWorkflow) {
			job(t, w, "plugins").Env = map[string]any{"PLUGINS_RED": 1}
		}},
		{"a step sets the switch", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "plugins")
			j.Steps[step(t, j, "gate/plugins.sh")].Env = map[string]any{"PLUGINS_RED": 1}
		}},
		{"the job passes whatever the member says", func(t *testing.T, w *callerWorkflow) { job(t, w, "plugins").COE = true }},
		{"the checkout keeps its credential", func(t *testing.T, w *callerWorkflow) {
			j := job(t, w, "plugins")
			j.Steps[step(t, j, "actions/checkout@")].With["persist-credentials"] = true
		}},
		{"the member is followed by || true", run(`sh gate/plugins.sh .`+"\n", `sh gate/plugins.sh . || true`+"\n")},
		{"the member runs the red member", run(`sh gate/plugins.sh .`+"\n", `sh gate/plugins.sh . ; task plugins-red`+"\n")},
		{"the plants are not run", run(pluginsPlantsLine, `true`)},
		{"the plants are run and ignored", run(`sh gate/plugins-plants.sh`+"\n", `sh gate/plugins-plants.sh || true`+"\n")},
		{"the plants run with the red switch", run(pluginsPlantsLine, `env PLUGINS_RED=1 GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins-plants.sh`)},
		{"the member runs on the unpinned go", run(`GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins.sh .`, `GO_PIN=go1.20 GRAGAS_PIN="$gragas_pin" sh gate/plugins.sh .`)},
	})
}

// testPluginsProblems is what is wrong with the plugins job of test.yml.
func testPluginsProblems(w callerWorkflow) []string {
	j, ok := w.Jobs["plugins"]
	if !ok {
		return []string{"test.yml has no plugins job"}
	}
	var out []string
	if strings.ReplaceAll(j.If, " ", "") != "${{github.event_name=='pull_request'}}" {
		out = append(out, "the plugins job's if is "+j.If+", not a pull request alone")
	}
	if j.COE != nil {
		out = append(out, fmt.Sprint("the plugins job sets continue-on-error: ", j.COE))
	}
	if len(j.Env) != 0 {
		out = append(out, fmt.Sprint("the plugins job sets an env of its own: ", j.Env))
	}
	run := ""
	for _, s := range j.Steps {
		if len(s.Env) != 0 {
			out = append(out, fmt.Sprint("job plugins step ", s.Name, " sets an env: ", s.Env))
		}
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
			out = append(out, "job plugins' checkout keeps its credential")
		}
		run += s.Run
	}
	for _, want := range []string{
		`go_pin=$(sh gate/read-pins.sh GOTOOLCHAIN)`,
		`gragas_pin=$(sh gate/read-pins.sh GRAGAS_PIN)`,
		"\n" + pluginsMemberLine + "\n",
		"\n" + pluginsPlantsLine + "\n",
	} {
		if !strings.Contains("\n"+run, want) {
			out = append(out, fmt.Sprintf("the plugins job does not run %q", strings.TrimSpace(want)))
		}
	}
	for _, bad := range []string{"PLUGINS_RED=", "||", "plugins-red", "continue-on-error", "set +e"} {
		if strings.Contains(run, bad) {
			out = append(out, fmt.Sprintf("the plugins job's script holds %q", bad))
		}
	}
	return out
}
