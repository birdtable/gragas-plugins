package workflows

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// releaseFile is the workflow that tags plugin bundles: a person dispatches it on main with the tags.
const releaseFile = ".github/workflows/release.yml"

type releaseStep struct {
	Name string         `yaml:"name"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
	Env  map[string]any `yaml:"env"`
	Run  string         `yaml:"run"`
}

type releaseWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		If          string            `yaml:"if"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []releaseStep     `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestTheReleaseWorkflowTagsOnlyWhatPlanPassed holds the release workflow to its comment: a person
// dispatches it on main alone, the input reaches a script only through the environment, the checkout keeps
// no credential, every plan runs before the one atomic push of tags, and each tag is rebuilt after it.
// Each plant breaks one of those and must be judged unsound.
func TestTheReleaseWorkflowTagsOnlyWhatPlanPassed(t *testing.T) {
	text := read(t, releaseFile)
	if p := releaseProblems(text); len(p) != 0 {
		t.Fatalf("%s: %s", releaseFile, strings.Join(p, "; "))
	}
	plants := []struct{ name, old, new string }{
		{"a push runs it", "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"the job's token gains another permission", "      contents: write\n", "      contents: write\n      pull-requests: write\n"},
		{"any branch may release", "    if: github.ref == 'refs/heads/main'\n", ""},
		{"the checkout keeps its credential", "persist-credentials: false", "persist-credentials: true"},
		{"the input is pasted into a script", `read -r -a tags <<< "$TAGS"`, `read -r -a tags <<< "${{ inputs.tags }}"`},
		{"no plan runs", `said=$(sh gate/release.sh plan "$tag")`, `said="release: plan: $tag at 0: bundle: sha256:` + strings.Repeat("0", 64) + `"`},
		{"the push is not atomic", "push --atomic", "push"},
		{"no tag is rebuilt", `said=$(sh gate/release.sh tagged "$tag")`, `said=""`},
	}
	for _, plant := range plants {
		if !strings.Contains(text, plant.old) {
			t.Errorf("plant %q: %s holds no %q", plant.name, releaseFile, plant.old)
			continue
		}
		if len(releaseProblems(strings.Replace(text, plant.old, plant.new, 1))) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

func releaseProblems(text string) []string {
	var w releaseWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{"does not parse: " + err.Error()}
	}
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "runs on "+strings.Join(keys, ", ")+", not workflow_dispatch alone")
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, "the workflow's token is not contents: read alone")
	}
	if len(w.Jobs) != 1 {
		return append(out, "holds more than the one release job")
	}
	for name, job := range w.Jobs {
		if job.If != "github.ref == 'refs/heads/main'" {
			out = append(out, "job "+name+" runs on a ref other than main")
		}
		if len(job.Permissions) != 1 || job.Permissions["contents"] != "write" {
			out = append(out, "job "+name+"'s token is not contents: write alone")
		}
		plan, push, tagged := -1, -1, -1
		for i, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
				out = append(out, "the checkout keeps its credential")
			}
			if strings.Contains(s.Run, "${{") {
				out = append(out, "step "+s.Name+" pastes an expression into its script: pass it through env")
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
		case plan < 0:
			out = append(out, "no step runs release.sh plan")
		case push < 0:
			out = append(out, "no step pushes the tags")
		case tagged < 0:
			out = append(out, "no step runs release.sh tagged")
		case !(plan < push && push < tagged):
			out = append(out, "the steps are not plan, then push, then tagged")
		}
	}
	return out
}
