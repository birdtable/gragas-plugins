package workflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	nightlyFile    = ".github/workflows/nightly.yml"
	goNightlyCall  = "birdtable/ci/.github/workflows/go-nightly.yml@main"
	windowsRunner  = "windows-latest"
	staticOnRunner = "sh gate/static-windows.sh"
	reportAction   = "birdtable/ci/actions/nightly-report@"
	reportMode     = "${{ github.ref == 'refs/heads/main' && 'issue' || 'summary' }}"
)

// nightWindowsChecks are the extra checks the night runs on Windows.
var nightWindowsChecks = []string{"static-windows", "plugins-configs", "plugins-configs-value", "plugins-configs-init"}

// TestTheNightRunsWindows: a pull request runs Linux alone, and nightly.yml runs on Windows
// the test legs (its os-pr names Windows), static-windows, plugins-configs, plugins-configs-value and
// plugins-configs-init. Risk: a Windows check that runs nowhere, and a Windows fault that reaches a release. Planted failures: each is judged unsound.
func TestTheNightRunsWindows(t *testing.T) {
	t.Parallel()
	set := func(k string, v any) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "nightly").With[k] = v }
	}
	entry := func(task string) string {
		return `{"task": "` + task + `", "timeout": 10, "systems": ["windows-latest"]}`
	}
	holdsCaller(t, nightlyFile, nightWindowsProblems, []callerPlant{
		{"no extra check", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "nightly").With, "extra-checks") }},
		{"no static on Windows", set("extra-checks", "["+entry("plugins-configs")+","+entry("plugins-configs-value")+","+entry("plugins-configs-init")+"]")},
		{"no configs check on Windows", set("extra-checks", "["+entry("static-windows")+","+entry("plugins-configs-value")+","+entry("plugins-configs-init")+"]")},
		{"no walk on Windows", set("extra-checks", "["+entry("static-windows")+","+entry("plugins-configs")+","+entry("plugins-configs-init")+"]")},
		{"no init tests on Windows", set("extra-checks", "["+entry("static-windows")+","+entry("plugins-configs")+","+entry("plugins-configs-value")+"]")},
		{"the checks on Linux", set("extra-checks", `[{"task": "static-windows"}, {"task": "plugins-configs"}, {"task": "plugins-configs-value"}, {"task": "plugins-configs-init"}]`)},
		{"test legs without Windows", set("os-pr", `["ubuntu-latest"]`)},
		{"test legs left to the default", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "nightly").With, "os-pr") }},
		{"another workflow", func(t *testing.T, w *callerWorkflow) { job(t, w, "nightly").Uses = goLibCall + "main" }},
		{"a branch's report in the standing issue", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "report").Steps[0].With, "mode") }},
		{"no report", func(t *testing.T, w *callerWorkflow) { delete(w.Jobs, "report") }},
		{"the night skipped by an if", func(t *testing.T, w *callerWorkflow) { job(t, w, "nightly").If = "false" }},
	})

	if taskfile := read(t, "Taskfile.yml"); !strings.Contains(taskfile, "- cmd: "+staticOnRunner+"\n") {
		t.Errorf("Taskfile.yml has no command %q: static-windows runs nothing", staticOnRunner)
	}
}

// nightWindowsProblems is what is wrong with what nightly.yml runs on Windows, and with where a run of it by hand
// reports: a dispatch on a branch writes to its own summary, since the standing issue is main's night alone.
func nightWindowsProblems(w callerWorkflow) []string {
	night, ok := w.Jobs["nightly"]
	if !ok {
		return []string{"nightly.yml has no nightly job"}
	}
	var out []string
	if night.Uses != goNightlyCall {
		out = append(out, fmt.Sprintf("the nightly job calls %q, not %s", night.Uses, goNightlyCall))
	}
	if night.If != "" {
		out = append(out, "the nightly job has an if:, so the night could be skipped")
	}
	v := night.With["os-pr"]
	if list, err := jsonList(v); err != nil || !slices.Contains(list, windowsRunner) {
		out = append(out, fmt.Sprintf("the night's os-pr is %v, which names no %s leg", v, windowsRunner))
	}
	reports := 0
	if report, ok := w.Jobs["report"]; ok {
		for _, step := range report.Steps {
			if !strings.HasPrefix(step.Uses, reportAction) {
				continue
			}
			reports++
			if step.With["mode"] != reportMode {
				out = append(out, fmt.Sprintf("the night's report has mode %v, not %s", step.With["mode"], reportMode))
			}
		}
	}
	if reports != 1 {
		out = append(out, fmt.Sprintf("nightly.yml reports %d times in its report job, not once", reports))
	}
	s, _ := night.With["extra-checks"].(string)
	var entries []struct {
		Task    string   `json:"task"`
		Systems []string `json:"systems"`
	}
	if err := json.Unmarshal([]byte(s), &entries); err != nil {
		return append(out, fmt.Sprintf("the night's extra-checks is %q, not a list of entries", s))
	}
	var onWindows []string
	for _, e := range entries {
		if slices.Contains(e.Systems, windowsRunner) {
			onWindows = append(onWindows, e.Task)
		}
	}
	if !slices.Equal(onWindows, nightWindowsChecks) {
		out = append(out, fmt.Sprintf("the night's checks on Windows are %v, not %v", onWindows, nightWindowsChecks))
	}
	return out
}
