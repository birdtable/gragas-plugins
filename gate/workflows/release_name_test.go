package workflows

import (
	"strings"
	"testing"
)

// releaseNamed is the proof job's if: a dispatch with an empty plugin proves nothing and so tags nothing.
const releaseNamed = "inputs.plugin != ''"

// TestTheReleaseWorkflowTakesPluginsByName: release.yml's input plugin is required and has no default, its input digest optional, and
// release-tags.sh ends with 0 for a folder under plugins/ alone: every other value, the empty one included,
// is red with no tag made and no line recorded.
func TestTheReleaseWorkflowTakesPluginsByName(t *testing.T) {
	t.Parallel()
	w, err := parseCaller(read(t, releaseFile))
	if err != nil {
		t.Fatal(err)
	}
	if p := releaseInputProblems(w); len(p) != 0 {
		t.Errorf("%s: %s", releaseFile, strings.Join(p, "; "))
	}

	for _, plugin := range []string{"", " ", "a-2", "a-1 ", "a-1\na-1", "a-1/1.0.0", "..", "*", "-a", "A-1"} {
		r := newTagsRepo(t, "plugins/a-1/1.0.0/plugin.json")
		said, tags, ledger, err := r.releaseTags(t, plugin)
		if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.HasPrefix(said, "release-tags: ") {
			t.Errorf("plugin %q: %v, tags %q, ledger %q, want a refusal and neither\n%s", plugin, err, tags, ledger, said)
		}
	}
}

// releaseInputProblems is what is wrong with release.yml's one input.
func releaseInputProblems(w callerWorkflow) []string {
	dispatch, _ := w.On["workflow_dispatch"].(map[string]any)
	inputs, _ := dispatch["inputs"].(map[string]any)
	in, ok := inputs["plugin"].(map[string]any)
	digest, hasDigest := inputs["digest"].(map[string]any)
	if len(inputs) != 2 || !ok || !hasDigest {
		return []string{"the inputs are not plugin and digest"}
	}
	var out []string
	if digest["required"] == true || digest["type"] != "string" {
		out = append(out, "the input digest is not an optional string")
	}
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
