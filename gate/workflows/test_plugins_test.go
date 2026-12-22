package workflows

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// testFile is the workflow that tests every pull request birdtable/ci's test caller runs: it calls go-lib.yml, whose extra check
// plugins-first, plugins-second (the plugins member in two halves), plugins-plants, plugins-pnpm (the eslint preset run by ESLint in a pnpm project) and ledger are its extra checks, a job each.
const testFile = ".github/workflows/test.yml"

// pluginsChecks are the extra checks' tasks in Taskfile.yml, in the order test.yml lists them.
var pluginsChecks = []string{"plugins-first", "plugins-second", "plugins-plants", "plugins-pnpm", "ledger", "plugins-configs"}

// configsSystems are the systems plugins-configs runs on; no other extra check names any.
const configsSystems = "[ubuntu-latest windows-latest]"

// pluginsTaskLines is the one command of each member's task: each half of the member without the red/ switch, with the
// pinned Go and gragas, and its plants.
var pluginsTaskLines = map[string]string{
	"plugins-first":   "env -u PLUGINS_RED PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .",
	"plugins-second":  "env -u PLUGINS_RED PLUGINS_SHARD=2 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .",
	"plugins-plants":  "env GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins-plants.sh",
	"plugins-pnpm":    "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C plugins/eslint test -count=1 ./_pnpm",
	"plugins-configs": "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -v ./_configs",
}

// TestTheSharedWorkflowRunsThePluginsMemberHard: test.yml's call names plugins-first, plugins-second and plugins-plants as extra checks,
// each a job of its own under the ten minutes an extra check may take, that every change runs, with the history
// its checkout needs; the first two run the halves of the plugins member, every bundle once, without PLUGINS_RED; and tools.lock puts the pinned task runner on the job's PATH. So C6, C18
// and the rest are held to every bundle in the pull request's own checks. Risk: a bundle with no case or no
// recording, red at the landing, green in the pull request. Planted failures: each is judged unsound.
func TestTheSharedWorkflowRunsThePluginsMemberHard(t *testing.T) {
	t.Parallel()
	checks := func(v string) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["extra-checks"] = v }
	}
	holdsCaller(t, testFile, extraCheckProblems, []callerPlant{
		{"no extra check", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "extra-checks") }},
		{"an empty list", checks(`[]`)},
		{"another task", checks(`[{"task": "plugins-red", "timeout": 10, "paths": ["**"]}, {"task": "plugins-second", "timeout": 10, "paths": ["**"]}, {"task": "plugins-plants", "timeout": 10, "paths": ["**"]}, {"task": "plugins-pnpm", "timeout": 10, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"a half left out", checks(`[{"task": "plugins-first", "timeout": 10, "paths": ["**"]}, {"task": "plugins-plants", "timeout": 10, "paths": ["**"]}, {"task": "plugins-pnpm", "timeout": 10, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"the plants left out", checks(`[{"task": "plugins-first", "timeout": 10, "paths": ["**"]}, {"task": "plugins-second", "timeout": 10, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"some paths alone", checks(`[{"task": "plugins-first", "timeout": 10, "paths": ["plugins/**"]}, {"task": "plugins-second", "timeout": 10, "paths": ["**"]}, {"task": "plugins-plants", "timeout": 10, "paths": ["**"]}, {"task": "plugins-pnpm", "timeout": 10, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"a system that is not Linux", checks(`[{"task": "plugins-first", "timeout": 10, "paths": ["**"], "systems": ["windows-latest"]}, {"task": "plugins-second", "timeout": 10, "paths": ["**"]}, {"task": "plugins-plants", "timeout": 10, "paths": ["**"]}, {"task": "plugins-pnpm", "timeout": 10, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"the pnpm check left out", checks(`[{"task": "plugins-first", "timeout": 10, "paths": ["**"]}, {"task": "plugins-second", "timeout": 10, "paths": ["**"]}, {"task": "plugins-plants", "timeout": 10, "paths": ["**"]}, {"task": "ledger", "timeout": 5, "paths": ["**"]}, {"task": "plugins-configs", "timeout": 10, "systems": ["ubuntu-latest", "windows-latest"], "paths": ["**"]}]`)},
		{"the configs check on Linux alone", func(t *testing.T, w *callerWorkflow) {
			c := job(t, w, "ci")
			list, _ := c.With["extra-checks"].(string)
			c.With["extra-checks"] = strings.Replace(list, `, "systems": ["ubuntu-latest", "windows-latest"]`, "", 1)
		}},
		{"a shallow checkout", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "fetch-depth") }},
	})

	taskfile, lock, pin := read(t, "Taskfile.yml"), read(t, "tools.lock"), pinOf(t, "TASK_PIN")
	if p := pluginsTaskProblems(taskfile); len(p) != 0 {
		t.Fatalf("Taskfile.yml: %s", strings.Join(p, "; "))
	}
	for name, p := range map[string][2]string{
		"the member with the red switch": {"env -u PLUGINS_RED PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}}", "env PLUGINS_RED=1 PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}}"},
		"a half run on the other half":   {"PLUGINS_SHARD=2 GO_PIN", "PLUGINS_SHARD=1 GO_PIN"},
		"the member run and ignored":     {"PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .", "PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh . || true"},
		"a failure ignored":              {"PLUGINS_SHARD=2 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .\n        timeout: 20m", "PLUGINS_SHARD=2 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .\n        ignore_error: true\n        timeout: 20m"},
	} {
		if n := strings.Count(taskfile, p[0]); n != 1 {
			t.Fatalf("plant %q: its text is in Taskfile.yml %d times, not once", name, n)
		}
		if len(pluginsTaskProblems(strings.Replace(taskfile, p[0], p[1], 1))) == 0 {
			t.Errorf("plant %q: Taskfile.yml judged sound", name)
		}
	}
	line := "task build github.com/go-task/task/v3/cmd/task@" + pin
	if !slices.Contains(strings.Split(strings.ReplaceAll(lock, "\r\n", "\n"), "\n"), line) {
		t.Errorf("tools.lock has no line %q: the extra check has no task runner, or not the pinned one", line)
	}
}

// extraCheckProblems is what is wrong with the extra check test.yml's call names.
func extraCheckProblems(w callerWorkflow) []string {
	ci, ok := w.Jobs["ci"]
	if !ok {
		return []string{"test.yml has no ci job"}
	}
	var out []string
	if fmt.Sprint(ci.With["fetch-depth"]) != "0" {
		out = append(out, "the ci job's fetch-depth is not 0: the plugins member reads the history")
	}
	s, _ := ci.With["extra-checks"].(string)
	var entries []map[string]any
	if err := json.Unmarshal([]byte(s), &entries); err != nil || len(entries) != len(pluginsChecks) {
		return append(out, fmt.Sprintf("extra-checks is %q, not the entries of %v", s, pluginsChecks))
	}
	for i, e := range entries {
		if e["task"] != pluginsChecks[i] {
			out = append(out, fmt.Sprintf("extra check %d runs %v, not %s", i+1, e["task"], pluginsChecks[i]))
		}
		if fmt.Sprint(e["paths"]) != "[**]" {
			out = append(out, fmt.Sprintf("the paths of %v are %v, not every path", e["task"], e["paths"]))
		}
		want := "10"
		if e["task"] == "ledger" {
			want = "5"
		}
		if fmt.Sprint(e["timeout"]) != want {
			out = append(out, fmt.Sprintf("the timeout of %v is %v, not %s", e["task"], e["timeout"], want))
		}
		if e["task"] == "plugins-configs" {
			if fmt.Sprint(e["systems"]) != configsSystems {
				out = append(out, fmt.Sprintf("the systems of %v are %v, not %s", e["task"], e["systems"], configsSystems))
			}
		} else if _, ok := e["systems"]; ok {
			out = append(out, fmt.Sprint("an extra check names systems, not the Linux default: ", e["systems"]))
		}
	}
	return out
}

// pluginsTaskProblems is what is wrong with the Taskfile's tasks the extra check runs.
func pluginsTaskProblems(text string) []string {
	var f struct {
		Tasks map[string]map[string]any `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(text), &f); err != nil {
		return []string{err.Error()}
	}
	var out []string
	cmds := func(name, key string) []string {
		var got []string
		list, _ := f.Tasks[name]["cmds"].([]any)
		for _, c := range list {
			m, ok := c.(map[string]any)
			if !ok || m["ignore_error"] != nil {
				out = append(out, fmt.Sprintf("task %s has a command in another shape: %v", name, c))
				continue
			}
			got = append(got, fmt.Sprint(m[key]))
		}
		return got
	}
	for name, want := range pluginsTaskLines {
		if got := cmds(name, "cmd"); !slices.Equal(got, []string{want}) {
			out = append(out, fmt.Sprintf("task %s runs %v, not %q", name, got, want))
		}
	}
	for _, name := range pluginsChecks {
		for k := range f.Tasks[name] {
			if k != "desc" && k != "cmds" {
				out = append(out, fmt.Sprintf("task %s sets %s", name, k))
			}
		}
	}
	return out
}

// pinOf is the value of a pin of gate/pins.conf.
func pinOf(t *testing.T, name string) string {
	t.Helper()
	for _, l := range strings.Split(strings.ReplaceAll(read(t, "gate/pins.conf"), "\r\n", "\n"), "\n") {
		if v, ok := strings.CutPrefix(l, name+"="); ok {
			return v
		}
	}
	t.Fatalf("gate/pins.conf has no %s", name)
	return ""
}
