package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The push tiers read what a push publishes and nothing else; every member that builds, tests or lints
// runs on CI. gate/hooks.allow holds the hook's bytes; these tests hold the Taskfile's tiers, the hosted
// jobs of test.yml and the hook's routing lines, each with plants. A push whose every ref is a branch under
// red/ runs task pre-push-red, which now holds the same members as pre-push.

// The files the tests read, by their slash paths from the root.
const (
	taskfileFile = "Taskfile.yml"
	prePushHook  = "hooks/pre-push"
	testWorkflow = ".github/workflows/test.yml"
)

// pushMembers are the members of pre-push and of pre-push-red, all of them: the secret scan, and hatch's read of secrets,
// listed names and private text over the pushed commits.
var pushMembers = []string{"secrets-push", "leak"}

// formMembers are the members task forms runs, which left the push for the hosted-forms job.
var formMembers = []string{"pins", "no-python", "gragas-state", "no-replace", "no-replace-plants", "go-work-exact", "secrets-plants", "leak-plants", "go-env", "env-plants", "hooks-plants", "workflows", "gitleaks-pair", "gitleaks-pair-plants", "go-tool-plants", "wasm-read-plants"}

// hostedMembers are the members that each have an entry of their own in test.yml's extra-checks, beside the shards of
// the plugins member, which shardTasks reads from the Taskfile.
var hostedMembers = []string{"go-tests", "go-tests-alone", "hosted-forms", "release-plants", "plugins-plants", "plugins-pnpm", "plugins-oasdiff-rules", "ledger", "plugins-load-first", "plugins-load-second", "os-words", "os-calls", "os-plants"}

// The hook's routing lines, each written once and in this order: the tier starts red, each ref the
// push names reads its remote name, and one that is not a branch under red/ makes the tier pre-push,
// before a deleted ref is skipped, so a deleted ref counts too. The task line runs the tier the loop
// chose, and is the hook's one run of task.
const (
	hookTierLine  = `tier=pre-push-red`
	hookReadLine  = `while read -r _ local_sha remote_ref _; do`
	hookRouteLine = `  case "$remote_ref" in refs/heads/red/?*) ;; *) tier=pre-push ;; esac`
	hookSkipLine  = `  [ "$local_sha" = "$zero" ] && continue`
	hookTaskLine  = `      go run "github.com/go-task/task/v3/cmd/task@${task_pin}" "$tier" </dev/null`
)

// landingTaskTail ends the line that runs the lander's tier.
const landingTaskTail = `task@{{.TASK_PIN}} pre-push secrets-staged wasm-read`

// leakFirstConfig is how the leak member is given the first secret config.
const leakFirstConfig = `--secrets-config gate/leaks-plugins.toml`

// readText is the file at the slash path rel from the root, each line ended by \n alone.
func readText(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// task is what the tests read of one task of the Taskfile.
type task struct {
	Deps []string
	Cmds []struct{ Cmd string }
}

// runs says whether one of the task's commands is as is asks.
func (k task) runs(is func(cmd string) bool) bool {
	return slices.ContainsFunc(k.Cmds, func(c struct{ Cmd string }) bool { return is(strings.TrimSpace(c.Cmd)) })
}

// tierProblems holds a Taskfile's text: pre-push and pre-push-red run exactly the push members, forms runs exactly the
// form members, and landing runs the push tier with the two reads no hosted job makes.
func tierProblems(taskfile string) []string {
	var doc struct{ Tasks map[string]task }
	if err := yaml.Unmarshal([]byte(taskfile), &doc); err != nil {
		return []string{fmt.Sprintf("%s: %v", taskfileFile, err)}
	}
	var bad []string
	for _, tier := range []struct {
		name string
		want []string
	}{{"pre-push", pushMembers}, {"pre-push-red", pushMembers}, {"forms", formMembers}} {
		held, ok := doc.Tasks[tier.name]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s: task %s: not in the file", taskfileFile, tier.name))
			continue
		}
		got := held.Deps
		for _, m := range tier.want {
			if !slices.Contains(got, m) {
				bad = append(bad, fmt.Sprintf("%s: %s does not run %s", taskfileFile, tier.name, m))
			}
		}
		for i, m := range got {
			if !slices.Contains(tier.want, m) || slices.Contains(got[:i], m) {
				bad = append(bad, fmt.Sprintf("%s: %s runs %s, which it must not, or twice", taskfileFile, tier.name, m))
			}
		}
	}
	if !doc.Tasks["landing"].runs(func(cmd string) bool { return strings.HasSuffix(cmd, landingTaskTail) }) {
		bad = append(bad, taskfileFile+": landing does not run pre-push, secrets-staged and wasm-read")
	}
	// The push tier reads gate/leaks-plugins.toml through leak alone, so the flag that names it is held here.
	if !doc.Tasks["leak"].runs(func(cmd string) bool { return strings.Contains(cmd, leakFirstConfig) }) {
		bad = append(bad, taskfileFile+": leak does not read gate/leaks-plugins.toml")
	}
	return bad
}

// shardTask is a task of the Taskfile that runs a shard of the plugins member, and its name.
var shardTask = regexp.MustCompile(`(?m)^  ([a-z-]+):\r?\n    desc: .*\r?\n    cmds:\r?\n      - cmd: env -u PLUGINS_RED PLUGINS_SHARD=[0-9]+ `)

// shardTasks are those tasks' names; a Taskfile it cannot read, or with none, gives a name no workflow holds.
func shardTasks() []string {
	b, err := os.ReadFile(filepath.Join(root, taskfileFile))
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, m := range shardTask.FindAllStringSubmatch(string(b), -1) {
		out = append(out, m[1])
	}
	if len(out) == 0 {
		return []string{"a shard of the plugins member"}
	}
	return out
}

// hostedProblems holds test.yml's text to an entry of extra-checks for every hosted member.
func hostedProblems(workflow string) []string {
	var bad []string
	for _, m := range append(shardTasks(), hostedMembers...) {
		if !strings.Contains(workflow, `{"task": "`+m+`", `) {
			bad = append(bad, fmt.Sprintf("%s: extra-checks has no job for %s, so no run holds it", testWorkflow, m))
		}
	}
	return bad
}

// hookProblems holds the pre-push hook's text to the routing: each routing line once and in its order,
// the route before the deleted-ref skip, tier set by those two lines alone, and task run once, on the
// tier.
func hookProblems(hook string) []string {
	var bad []string
	at := map[string]int{}
	var code []string
	for i, l := range strings.Split(hook, "\n") {
		s := strings.TrimSpace(l)
		if strings.HasPrefix(s, "#") {
			continue
		}
		code = append(code, l)
		for _, want := range []string{hookTierLine, hookReadLine, hookRouteLine, hookSkipLine, hookTaskLine} {
			if l == want {
				if _, ok := at[want]; ok {
					bad = append(bad, fmt.Sprintf("%s:%d writes %q a second time", prePushHook, i+1, want))
				}
				at[want] = i + 1
			}
		}
		if strings.Contains(l, "tier=") && l != hookTierLine && l != hookRouteLine {
			bad = append(bad, fmt.Sprintf("%s:%d sets the tier, which the routing lines alone set: %q", prePushHook, i+1, s))
		}
	}
	for _, want := range []string{hookTierLine, hookReadLine, hookRouteLine, hookSkipLine, hookTaskLine} {
		if at[want] == 0 {
			bad = append(bad, fmt.Sprintf("%s has no line %q", prePushHook, want))
		}
	}
	if len(bad) != 0 {
		return bad
	}
	if at[hookTierLine] >= at[hookReadLine] || at[hookReadLine]+1 != at[hookRouteLine] || at[hookRouteLine] >= at[hookSkipLine] || at[hookSkipLine] >= at[hookTaskLine] {
		bad = append(bad, fmt.Sprintf("%s: the routing lines are out of order (tier %d, read %d, route %d, skip %d, task %d): the tier starts red, the route is the loop's first line, before a deleted ref is skipped, and task runs after the loop", prePushHook, at[hookTierLine], at[hookReadLine], at[hookRouteLine], at[hookSkipLine], at[hookTaskLine]))
	}
	runs := 0
	for _, l := range code {
		if strings.Contains(l, "go-task/task/v3/cmd/task@") {
			runs++
		}
	}
	if runs != 1 {
		bad = append(bad, fmt.Sprintf("%s runs task on %d lines, not on the one that runs the tier", prePushHook, runs))
	}
	return bad
}

// plant is text with old, written once in it, replaced by repl.
func plant(t *testing.T, text, old, repl string) string {
	t.Helper()
	if n := strings.Count(text, old); n != 1 {
		t.Fatalf("the plant's text %q is in the tree's file %d times, not once: the plant plants nothing", old, n)
	}
	return strings.Replace(text, old, repl, 1)
}

// redPlant is one change to a file of the pair and the words its problem must hold.
type redPlant struct{ old, new, want string }

// holdsWithPlants runs check on the tree's text, the clean control, which must be green, then on each
// plant, which must be red with its words.
func holdsWithPlants(t *testing.T, rel string, check func(string) []string, plants map[string]redPlant) {
	t.Helper()
	text := readText(t, rel)
	if got := check(text); len(got) != 0 {
		t.Fatalf("the tree's %s is red:\n%s", rel, strings.Join(got, "\n"))
	}
	for name, p := range plants {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := strings.Join(check(plant(t, text, p.old, p.new)), "\n")
			if got == "" {
				t.Fatalf("%s with %s is green", rel, name)
			}
			if !strings.Contains(got, p.want) {
				t.Errorf("%s with %s says:\n%s\nwant %q in it", rel, name, got, p.want)
			}
		})
	}
}

// TestThePushTierReadsAndNothingElse holds Taskfile.yml's tiers. Each plant is red: a read dropped from
// the push, a member added to it, a form member dropped, landing without one of its reads, and a tier written twice.
func TestThePushTierReadsAndNothingElse(t *testing.T) {
	t.Parallel()
	const pushTier = "  pre-push:\n    desc: What a push must pass - the reading of secrets, listed names and private text over the pushed commits\n    deps: [secrets-push, leak]"
	holdsWithPlants(t, taskfileFile, tierProblems, map[string]redPlant{
		"secrets dropped":        {pushTier, "  pre-push:\n    desc: What a push must pass - the reading of secrets, listed names and private text over the pushed commits\n    deps: [leak]", "pre-push does not run secrets-push"},
		"leak dropped":           {pushTier, "  pre-push:\n    desc: What a push must pass - the reading of secrets, listed names and private text over the pushed commits\n    deps: [secrets-push]", "pre-push does not run leak"},
		"go-tests in the push":   {pushTier, "  pre-push:\n    desc: What a push must pass - the reading of secrets, listed names and private text over the pushed commits\n    deps: [secrets-push, leak, go-tests]", "pre-push runs go-tests"},
		"the red tier gone":      {"  pre-push-red:\n", "  pre-push-light:\n", "task pre-push-red:"},
		"a form member dropped":  {"go-work-exact, secrets-plants", "secrets-plants", "forms does not run go-work-exact"},
		"landing without a read": {" pre-push secrets-staged wasm-read", " pre-push secrets-staged", "landing does not run"},
		"leak without a config":  {" --secrets-config gate/leaks-plugins.toml --max", " --max", "leak does not read"},
		"no push tier":           {"  pre-push:\n", "  pre-push-light:\n", "task pre-push:"},
		"the push tier twice":    {"  pre-push-red:\n", "  pre-push:\n", `"pre-push" already defined`},
	})
}

// TestEveryMemberOffThePushHasAHostedJob holds test.yml's extra-checks.
func TestEveryMemberOffThePushHasAHostedJob(t *testing.T) {
	t.Parallel()
	holdsWithPlants(t, testWorkflow, hostedProblems, map[string]redPlant{
		"no go tests":       {`{"task": "go-tests", `, `{"task": "go-test", `, "no job for go-tests,"},
		"no form members":   {`{"task": "hosted-forms", `, `{"task": "forms", `, "no job for hosted-forms"},
		"no os calls":       {`{"task": "os-calls", `, `{"task": "os-call", `, "no job for os-calls,"},
		"no release plants": {`{"task": "release-plants", `, `{"task": "release-plan", `, "no job for release-plants"},
		"no third shard":    {`{"task": "plugins-third", `, `{"task": "plugins-3rd", `, "no job for plugins-third"},
	})
}

// TestTheHookRoutesOnlyAnAllRedPushToTheRedTier holds hooks/pre-push's routing lines. Each plant is
// red: no route, a route that lightens every branch, the route after the deleted-ref skip, the red task
// named outright, the tier set a second time, and a second run of task.
func TestTheHookRoutesOnlyAnAllRedPushToTheRedTier(t *testing.T) {
	t.Parallel()
	holdsWithPlants(t, prePushHook, hookProblems, map[string]redPlant{
		"no route":             {hookRouteLine + "\n", "", "has no line"},
		"every branch":         {"refs/heads/red/?*)", "refs/heads/*)", "has no line"},
		"route after the skip": {hookRouteLine + "\n" + hookSkipLine + "\n", hookSkipLine + "\n" + hookRouteLine + "\n", "out of order"},
		"the red task named":   {`"$tier" </dev/null`, `pre-push-red </dev/null`, "has no line"},
		"the tier set again":   {hookSkipLine + "\n", hookSkipLine + "\n  tier=pre-push-red\n", "sets the tier"},
		"a second run":         {hookTaskLine + "\n", hookTaskLine + "\n" + hookTaskLine + "\n", "a second time"},
	})
}
