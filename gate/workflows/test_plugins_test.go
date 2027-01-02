package workflows

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// testFile is the workflow that tests every pull request birdtable/ci's test caller runs: it calls go-lib.yml, whose extra check
// the shards of the plugins member (plugins-first and on), plugins-plants, plugins-pnpm (tools run from npm) and ledger are its extra checks, a job each.
// The package gate/installs/_configs is four checks, so that each stays under the ten minutes; the night runs it as
// plugins-configs, plugins-configs-value and plugins-configs-init.
const testFile = ".github/workflows/test.yml"

// shards are the tasks of Taskfile.yml that run a shard of the plugins member, in the order of their numbers.
var shards = shardTasks()

// pluginsChecks are the extra checks' tasks in Taskfile.yml, in the order test.yml lists them.
var pluginsChecks = append(slices.Clone(shards), "plugins-plants", "plugins-pnpm", "plugins-oasdiff-rules", "ledger", "plugins-configs-ordinary", "plugins-configs-rest", "plugins-configs-value", "plugins-configs-init")

// extraChecks are every extra check test.yml names: the plugins members' and the checks the push left to CI.
var extraChecks = append(slices.Clone(pluginsChecks), "go-tests", "go-tests-alone", "hosted-forms", "release-plants", "os-words", "os-calls", "os-plants", "plugins-load-first", "plugins-load-second")

// pluginsTaskLines is the one command of each member's task: each shard of the member without the red/ switch, with the
// pinned Go and gragas, numbered from 1 with no gap, and its plants.
var pluginsTaskLines = withShards(map[string]string{
	"plugins-plants":        "env GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins-plants.sh",
	"plugins-pnpm":          `sh gate/go-work.sh test . "{{.GO}}" plugins/biome:./_npm plugins/dependency-cruiser:./_npm plugins/eslint:./_pnpm plugins/html-validate:./_npm plugins/knip:./_npm plugins/markdownlint-cli2:./_npm plugins/publint:./_npm plugins/stylelint:./_npm plugins/tsc:./_npm`,
	"plugins-oasdiff-rules": `sh gate/ci-prepare.sh oasdiff && sh gate/go-work.sh test . "{{.GO}}" plugins/oasdiff:./_rules`,
	"plugins-configs":       "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -timeout 15m -v -skip '^(TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs",
	// Each pattern run in one check is skipped in the others: each test of the package is in exactly one of them.
	"plugins-configs-ordinary": "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -timeout 15m -v -run '^TestCheckWithAnOrdinaryConfig$' ./_configs",
	"plugins-configs-rest":     "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -timeout 15m -v -skip '^(TestCheckWithAnOrdinaryConfig|TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs",
	"plugins-configs-value":    "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -timeout 15m -v -run '^TestAWeakerLineIsKeptWithItsNumber$' ./_configs",
	"plugins-configs-init":     "env -u GOWORK -u GOFLAGS GOPRIVATE=github.com/birdtable {{.GO}} -C gate/installs test -count=1 -timeout 15m -v -run '^(TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs",
})

// shardTasks reads the shard tasks from Taskfile.yml. With none, or none it can read, it gives one that is not there.
func shardTasks() []string {
	var f struct {
		Tasks map[string]struct {
			Cmds []any `yaml:"cmds"`
		} `yaml:"tasks"`
	}
	b, err := os.ReadFile(filepath.Join(root, "Taskfile.yml"))
	if err == nil {
		err = yaml.Unmarshal(b, &f)
	}
	number := map[string]int{}
	for name, task := range f.Tasks {
		for _, c := range task.Cmds {
			m, _ := c.(map[string]any)
			if got := shardSet.FindStringSubmatch(fmt.Sprint(m["cmd"])); got != nil {
				number[name], _ = strconv.Atoi(got[1])
			}
		}
	}
	if err != nil || len(number) == 0 {
		return []string{"a shard of the plugins member"}
	}
	return slices.SortedFunc(maps.Keys(number), func(a, b string) int { return cmp.Or(number[a]-number[b], strings.Compare(a, b)) })
}

// withShards adds to lines the command of each shard task.
func withShards(lines map[string]string) map[string]string {
	for i, name := range shards {
		lines[name] = fmt.Sprintf("env -u PLUGINS_RED PLUGINS_SHARD=%d GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .", i+1)
	}
	return lines
}

// TestTheSharedWorkflowRunsThePluginsMemberHard: test.yml's call names every shard and plugins-plants as extra checks,
// each a job of its own under the ten minutes an extra check may take, that every change runs, with the history
// its checkout needs; the shards run the plugins member, every bundle once, without PLUGINS_RED; and tools.lock puts the pinned task runner on the job's PATH. So C6, C18
// and the rest are held to every bundle in the pull request's own checks. Risk: a bundle with no case or no
// recording, red at the landing, green in the pull request. Planted failures: each is judged unsound.
func TestTheSharedWorkflowRunsThePluginsMemberHard(t *testing.T) {
	t.Parallel()
	checks := func(v string) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) { job(t, w, "ci").With["extra-checks"] = v }
	}
	// swap plants one fault in the real line, whose text from must hold once: the planted line is the real one but
	// for that fault, so nothing else can turn it red.
	swap := func(from, to string) func(*testing.T, *callerWorkflow) {
		return func(t *testing.T, w *callerWorkflow) {
			ci := job(t, w, "ci")
			list, _ := ci.With["extra-checks"].(string)
			if n := strings.Count(list, from); n != 1 {
				t.Fatalf("the extra-checks line holds %q %d times, not once", from, n)
			}
			ci.With["extra-checks"] = strings.Replace(list, from, to, 1)
		}
	}
	// entry is a check's entry in the real line, and the comma after it.
	entry := func(task string) string { return `{"task": "` + task + `", "timeout": 10, "paths": ["**"]}, ` }
	holdsCaller(t, testFile, extraCheckProblems, []callerPlant{
		{"no extra check", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "extra-checks") }},
		{"an empty list", checks(`[]`)},
		{"another task", swap(`"task": "plugins-first"`, `"task": "plugins-red"`)},
		{"a shard left out", swap(entry("plugins-third"), "")},
		{"the plants left out", swap(entry("plugins-plants"), "")},
		{"some paths alone", swap(entry("plugins-first"), strings.Replace(entry("plugins-first"), `"**"`, `"plugins/**"`, 1))},
		{"a system that is not Linux", swap(entry("plugins-first"), strings.Replace(entry("plugins-first"), `"paths"`, `"systems": ["windows-latest"], "paths"`, 1))},
		{"the pnpm check left out", swap(entry("plugins-pnpm"), "")},
		{"a check the push left to CI is gone", swap(", "+strings.TrimSuffix(entry("release-plants"), ", "), "")},
		{"the configs check on Windows too", swap(entry("plugins-configs-rest"), strings.Replace(entry("plugins-configs-rest"), `"paths"`, `"systems": ["ubuntu-latest", "windows-latest"], "paths"`, 1))},
		{"the ordinary half of the configs check left out", swap(entry("plugins-configs-ordinary"), "")},
		{"the other half of the configs check left out", swap(entry("plugins-configs-rest"), "")},
		{"the walk's check left out", swap(entry("plugins-configs-value"), "")},
		{"the check of init's two tests left out", swap(entry("plugins-configs-init"), "")},
		{"a shallow checkout", func(t *testing.T, w *callerWorkflow) { delete(job(t, w, "ci").With, "fetch-depth") }},
	})

	taskfile, lock, pin := read(t, "Taskfile.yml"), read(t, "tools.lock"), pinOf(t, "TASK_PIN")
	if p := pluginsTaskProblems(taskfile); len(p) != 0 {
		t.Fatalf("Taskfile.yml: %s", strings.Join(p, "; "))
	}
	for name, p := range map[string][2]string{
		"the halves skip another pattern":     {"-skip '^(TestCheckWithAnOrdinaryConfig|TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$'", "-skip '^TestCheck'"},
		"the walk run in the rest too":        {"-skip '^(TestCheckWithAnOrdinaryConfig|TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$'", "-skip '^(TestCheckWithAnOrdinaryConfig|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$'"},
		"init's tests run in the rest too":    {"-skip '^(TestCheckWithAnOrdinaryConfig|TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$'", "-skip '^(TestCheckWithAnOrdinaryConfig|TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff)$'"},
		"the walk run in the night's too":     {"-timeout 15m -v -skip '^(TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs", "-timeout 15m -v -skip '^(TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs"},
		"init's tests run in the night's too": {"-timeout 15m -v -skip '^(TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs", "-timeout 15m -v -skip '^(TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff)$' ./_configs"},
		"the walk run by no check":            {"-run '^TestAWeakerLineIsKeptWithItsNumber$'", "-run '^TestNone$'"},
		"init's tests run by no check":        {"-run '^(TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$'", "-run '^TestNone$'"},
		"the night's check cut to a half":     {"-timeout 15m -v -skip '^(TestAWeakerLineIsKeptWithItsNumber|TestAProjectKeepsItsRulesAtOff|TestAGoProjectWithNoModuleIsTold|TestTheLinesOfInitRunEachPackagesOwnConfig)$' ./_configs", "-timeout 15m -v -run '^TestCheckWithAnOrdinaryConfig$' ./_configs"},
		"the member with the red switch":      {"env -u PLUGINS_RED PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}}", "env PLUGINS_RED=1 PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}}"},
		"a shard run as another":              {"PLUGINS_SHARD=3 GO_PIN", "PLUGINS_SHARD=1 GO_PIN"},
		"the member run and ignored":          {"PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .", "PLUGINS_SHARD=1 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh . || true"},
		"a failure ignored":                   {"PLUGINS_SHARD=2 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .\n        timeout: 20m", "PLUGINS_SHARD=2 GO_PIN={{.GO_PIN}} GRAGAS_PIN={{.GRAGAS_PIN}} sh gate/plugins.sh .\n        ignore_error: true\n        timeout: 20m"},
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
	if err := json.Unmarshal([]byte(s), &entries); err != nil || len(entries) != len(extraChecks) {
		return append(out, fmt.Sprintf("extra-checks is %q, not the entries of %v", s, extraChecks))
	}
	for i, e := range entries {
		if e["task"] != extraChecks[i] {
			out = append(out, fmt.Sprintf("extra check %d runs %v, not %s", i+1, e["task"], extraChecks[i]))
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
		if _, ok := e["systems"]; ok {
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
	for _, name := range append(slices.Clone(pluginsChecks), "plugins-configs") {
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
