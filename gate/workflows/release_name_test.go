package workflows

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// releaseNamed is the proof job's if: a dispatch with an empty plugin proves nothing and so tags nothing.
const releaseNamed = "inputs.plugin != ''"

// TestTheReleaseWorkflowTakesPluginsByName: release.yml's input plugin is required and has no default, and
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
		said, tags, ledger, err := r.releaseTags(t, plugin, expected("a-1/v1.0.0"))
		if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.HasPrefix(said, "release-tags: ") {
			t.Errorf("plugin %q: %v, tags %q, ledger %q, want a refusal and neither\n%s", plugin, err, tags, ledger, said)
		}
	}
}

// releaseInputProblems is what is wrong with release.yml's two inputs.
func releaseInputProblems(w callerWorkflow) []string {
	dispatch, _ := w.On["workflow_dispatch"].(map[string]any)
	inputs, _ := dispatch["inputs"].(map[string]any)
	if names := slices.Sorted(maps.Keys(inputs)); !slices.Equal(names, []string{"expect", "plugin"}) {
		return []string{"the inputs are not expect and plugin"}
	}
	var out []string
	for _, name := range []string{"expect", "plugin"} {
		in, _ := inputs[name].(map[string]any)
		if in["required"] != true {
			out = append(out, "the input "+name+" is not required")
		}
		if _, ok := in["default"]; ok {
			out = append(out, "the input "+name+" has a default")
		}
		if in["type"] != "string" {
			out = append(out, "the input "+name+" is not a string")
		}
	}
	return out
}

// releaseInput plants a setting of an input.
func releaseInput(input, k string, v any) func(*testing.T, *callerWorkflow) {
	return func(t *testing.T, w *callerWorkflow) {
		dispatch, _ := w.On["workflow_dispatch"].(map[string]any)
		inputs, _ := dispatch["inputs"].(map[string]any)
		in, ok := inputs[input].(map[string]any)
		if !ok {
			t.Fatal("the workflow has no input " + input + " to plant in")
		}
		in[k] = v
	}
}
