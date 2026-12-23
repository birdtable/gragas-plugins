package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheReleaseWorkflowTakesOnePluginByName: release.yml's input plugin is required and has no default, and
// the step of its plugin job, run as the workflow holds it, ends with 0 for a folder under plugins/ and is red
// for every other value, the empty one included.
func TestTheReleaseWorkflowTakesOnePluginByName(t *testing.T) {
	t.Parallel()
	w, err := parseCaller(read(t, releaseFile))
	if err != nil {
		t.Fatal(err)
	}
	if p := releaseInputProblems(w); len(p) != 0 {
		t.Fatalf("%s: %s", releaseFile, strings.Join(p, "; "))
	}
	j := job(t, &w, releaseNameJob)
	if len(j.Steps) != 2 {
		t.Fatalf("the %s job holds %d steps, not a checkout and the check", releaseNameJob, len(j.Steps))
	}

	dir := t.TempDir()
	for _, d := range []string{"plugins/a-1/1.0.0", "gate"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(d)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "plugins", "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for plugin, taken := range map[string]bool{
		"a-1":       true,
		"":          false,
		" ":         false,
		"a-2":       false,
		"file":      false,
		"a-1 ":      false,
		"a-1\na-1":  false,
		"a-1/1.0.0": false,
		"..":        false,
		"../gate":   false,
		"*":         false,
		"-a":        false,
		"A-1":       false,
	} {
		cmd := exec.CommandContext(t.Context(), "sh", "-e")
		cmd.Stdin = strings.NewReader(j.Steps[1].Run)
		cmd.Dir, cmd.Env = dir, append(os.Environ(), "PLUGIN="+plugin)
		out, err := cmd.CombinedOutput()
		if taken != (err == nil) {
			t.Errorf("plugin %q: taken %v, want %v\n%s", plugin, err == nil, taken, out)
		}
	}
}

// releaseNameJob is release.yml's job that refuses a plugin input naming no plugin folder, before the proof.
const releaseNameJob = "plugin"

// releaseInputProblems is what is wrong with release.yml's one input.
func releaseInputProblems(w callerWorkflow) []string {
	dispatch, _ := w.On["workflow_dispatch"].(map[string]any)
	inputs, _ := dispatch["inputs"].(map[string]any)
	in, ok := inputs["plugin"].(map[string]any)
	if len(inputs) != 1 || !ok {
		return []string{"the inputs are not plugin alone"}
	}
	var out []string
	if in["required"] != true {
		out = append(out, "the input plugin is not required")
	}
	if _, ok := in["default"]; ok {
		out = append(out, "the input plugin has a default")
	}
	if in["type"] != "string" {
		out = append(out, "the input plugin is not a string")
	}
	return out
}

// releaseNameProblems is what is wrong with the plugin job: a checkout of the commit dispatched, then one step
// that reads the input from its environment, neither skipped nor passed when red.
func releaseNameProblems(j *callerJob) []string {
	var out []string
	if j.If != "" || j.COE != nil || j.Uses != "" || j.Needs != nil || len(j.Env) != 0 || len(j.Permissions) != 0 {
		out = append(out, "the plugin job sets more than its steps")
	}
	if len(j.Steps) != 2 {
		return append(out, "the plugin job is not a checkout and the check")
	}
	for _, s := range j.Steps {
		if s.If != "" || s.COE != nil {
			out = append(out, "a step of the plugin job has an if: or continue-on-error:")
		}
	}
	checkout, check := j.Steps[0], j.Steps[1]
	if !strings.HasPrefix(checkout.Uses, "actions/checkout@") || !soundUse(checkout.Uses) {
		out = append(out, "the first step is not actions/checkout at a full commit")
	}
	if len(checkout.With) != 1 || checkout.With["persist-credentials"] != false {
		out = append(out, "the checkout sets more than persist-credentials: false, so it may read another commit")
	}
	if check.Uses != "" || len(check.Env) != 1 || check.Env["PLUGIN"] != "${{ inputs.plugin }}" {
		out = append(out, "the check does not read the input plugin from its environment")
	}
	if check.Run == "" || strings.Contains(check.Run, "${{") {
		out = append(out, "the check runs nothing, or pastes an expression into its script")
	}
	return out
}

// releaseInput plants a setting of the input plugin.
func releaseInput(k string, v any) func(*testing.T, *callerWorkflow) {
	return func(t *testing.T, w *callerWorkflow) {
		dispatch, _ := w.On["workflow_dispatch"].(map[string]any)
		inputs, _ := dispatch["inputs"].(map[string]any)
		in, ok := inputs["plugin"].(map[string]any)
		if !ok {
			t.Fatal("the workflow has no input plugin to plant in")
		}
		in[k] = v
	}
}
