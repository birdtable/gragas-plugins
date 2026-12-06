package workflows

import (
	"fmt"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// testFile is the workflow every pull request runs.
const testFile = ".github/workflows/test.yml"

type testPluginsWorkflow struct {
	Jobs map[string]struct {
		If    string          `yaml:"if"`
		Needs any             `yaml:"needs"`
		COE   any             `yaml:"continue-on-error"`
		Env   map[string]any  `yaml:"env"`
		Steps []redBundleStep `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestThePullRequestRunsThePluginsMemberHard: test.yml has a plugins job that runs on a pull request and
// runs gate/plugins.sh with the pinned Go and gragas and without PLUGINS_RED, so C6, C18 and the rest are
// held to every bundle in the pull request's own checks, whatever branch it comes from and whether or not
// its head went through a hard pre-push. The job may not be made to pass whatever the member says
// (continue-on-error), may not be skipped on a pull request, and may not set the switch that relaxes the
// member on a red/ push, in its own env or its steps'. Risk: a bundle with no case or no recording, red at
// the landing, green in the pull request. Planted failures: each is judged unsound.
func TestThePullRequestRunsThePluginsMemberHard(t *testing.T) {
	t.Parallel()
	text := read(t, testFile)
	for _, p := range testPluginsProblems(text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"the job runs on a push alone", "    if: ${{ github.event_name == 'pull_request' }}\n    runs-on: ubuntu-latest\n    timeout-minutes: 30\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member", "    if: ${{ github.event_name == 'push' }}\n    runs-on: ubuntu-latest\n    timeout-minutes: 30\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member"},
		{"the job is left out", "  plugins:\n    if:", "  plugins-moved:\n    if:"},
		{"the member runs with the red switch", `env -u PLUGINS_RED GO_PIN="$go_pin"`, `env PLUGINS_RED=1 GO_PIN="$go_pin"`},
		{"the member is run with the switch left to the caller", `env -u PLUGINS_RED GO_PIN="$go_pin"`, `env GO_PIN="$go_pin"`},
		{"the job sets the switch", "    timeout-minutes: 30\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member", "    timeout-minutes: 30\n    env:\n      PLUGINS_RED: 1\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member"},
		{"the job passes whatever the member says", "    if: ${{ github.event_name == 'pull_request' }}\n    runs-on: ubuntu-latest\n    timeout-minutes: 30\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member", "    if: ${{ github.event_name == 'pull_request' }}\n    continue-on-error: true\n    runs-on: ubuntu-latest\n    timeout-minutes: 30\n    defaults:\n      run:\n        shell: bash\n    steps:\n      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1\n        with:\n          fetch-depth: 0\n          persist-credentials: false\n      - uses: actions/setup-go@b7ad1dad31e06c5925ef5d2fc7ad053ef454303e # v7.0.0\n        with:\n          go-version-file: go.work\n          cache: false\n      - name: the plugins member"},
		{"the member is followed by || true", `sh gate/plugins.sh .` + "\n", `sh gate/plugins.sh . || true` + "\n"},
		{"the member runs the red member", `sh gate/plugins.sh .` + "\n", `sh gate/plugins.sh . ; task plugins-red` + "\n"},
		{"the plants are not run", `env GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins-plants.sh`, `true`},
		{"the plants are run and ignored", `sh gate/plugins-plants.sh` + "\n", `sh gate/plugins-plants.sh || true` + "\n"},
		{"the plants run with the red switch", `env GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins-plants.sh`, `env PLUGINS_RED=1 GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins-plants.sh`},
		{"the member runs on the unpinned go",`GO_PIN="$go_pin" GRAGAS_PIN="$gragas_pin" sh gate/plugins.sh .`, `GO_PIN=go1.20 GRAGAS_PIN="$gragas_pin" sh gate/plugins.sh .`},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, testFile, plant.old)
			continue
		}
		if len(testPluginsProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// testPluginsProblems is what is wrong with the plugins job of test.yml's text.
func testPluginsProblems(text string) []string {
	var w testPluginsWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{err.Error()}
	}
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
		"\nenv -u PLUGINS_RED GO_PIN=\"$go_pin\" GRAGAS_PIN=\"$gragas_pin\" sh gate/plugins.sh .\n",
		"\nenv GO_PIN=\"$go_pin\" GRAGAS_PIN=\"$gragas_pin\" sh gate/plugins-plants.sh\n",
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
