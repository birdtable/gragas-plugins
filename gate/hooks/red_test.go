package hooks

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The red/ pair. A push whose every ref is a branch under red/ runs task pre-push-red, which is pre-push
// less its two Go members, so a branch that carries a planted break gets past the hook to CI; test.yml
// runs on a push to red/** and its call of go-lib.yml tests a push on Linux alone. gate/hooks.allow holds the hook's bytes; these tests say what
// its routing lines must be, and hold the Taskfile's two tiers and the workflow's trigger, each with
// plants.

// The files the pair spans, by their slash paths from the root.
const (
	taskfileFile = "Taskfile.yml"
	testWorkflow = ".github/workflows/test.yml"
	prePushHook  = "hooks/pre-push"
)

// goMembers are the members of pre-push that pre-push-red leaves out, and the only ones: CI runs them.
var goMembers = []string{"go-tests", "go-tests-alone"}

// The one member the red tier swaps rather than leaves out: pre-push runs plugins, and pre-push-red runs
// plugins-red in its place, the same member with PLUGINS_RED=1, which accepts a new bundle that has no
// case or recording yet (gate/plugins.sh). plugins itself never runs on a red/ push, so the hard member
// is the one the PR's checks, the drain and the landing run.
const (
	hardPlugins = "plugins"
	redPlugins  = "plugins-red"
)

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

// test.yml's call of the shared go-lib.yml chooses the systems by two settings, and each must open with a
// push's choice: a push, to a branch under red/ or to main, runs the Linux leg alone and spends no macOS
// runner, before the pull request's legs are chosen. A pull request's legs are the call's to choose. Each
// setting is written once, as a plain value (no quotes), on its own line.
const (
	redOSPR  = `os-pr: ${{ github.event_name == 'push' && '["ubuntu-latest"]' || `
	redMacOS = `macos: ${{ github.event_name == 'push' && 'never' || `
)

// readText is the file at the slash path rel from the root, each line ended by \n alone.
func readText(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// indent is the count of spaces l opens with.
func indent(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// block is the lines under the line that is exactly head, up to the next line that is not blank, not a
// comment and not indented past head. It is an error when no line is head, and when two are.
func block(text, head string) ([]string, error) {
	var out []string
	found, in := false, false
	for _, l := range strings.Split(text, "\n") {
		if l == head {
			if found {
				return nil, fmt.Errorf("%q is written twice", strings.TrimSpace(head))
			}
			found, in = true, true
			continue
		}
		if !in {
			continue
		}
		if s := strings.TrimSpace(l); s != "" && !strings.HasPrefix(s, "#") && indent(l) <= indent(head) {
			in = false
			continue
		}
		out = append(out, l)
	}
	if !found {
		return nil, fmt.Errorf("no line %q", head)
	}
	return out, nil
}

// items is the one `key: [a, b]` line of lines read as its items, each with its quotes taken off. It is
// an error when no line or two lines hold key, and when the value is not a list of names.
func items(lines []string, key string) ([]string, error) {
	var out []string
	n := 0
	for _, l := range lines {
		v, ok := strings.CutPrefix(strings.TrimSpace(l), key+":")
		if !ok {
			continue
		}
		n++
		v = strings.TrimSpace(v)
		inner, open := strings.CutPrefix(v, "[")
		inner, shut := strings.CutSuffix(inner, "]")
		if !open || !shut {
			return nil, fmt.Errorf("%s is %q, not a list in [ ]", key, v)
		}
		for _, f := range strings.Split(inner, ",") {
			f = strings.Trim(strings.TrimSpace(f), `'"`)
			if f == "" {
				return nil, fmt.Errorf("%s %q holds an empty item", key, v)
			}
			out = append(out, f)
		}
	}
	switch n {
	case 0:
		return nil, fmt.Errorf("no %s line", key)
	case 1:
		return out, nil
	default:
		return nil, fmt.Errorf("%d %s lines", n, key)
	}
}

// tierProblems holds a Taskfile's text to the red tier: pre-push runs both Go members, and pre-push-red
// runs every member of pre-push but those two, each once, and nothing else, with plugins-red for plugins.
func tierProblems(taskfile string) []string {
	var bad []string
	deps := func(name string) []string {
		b, err := block(taskfile, "  "+name+":")
		if err == nil {
			var d []string
			if d, err = items(b, "deps"); err == nil {
				return d
			}
		}
		bad = append(bad, fmt.Sprintf("%s: task %s: %v", taskfileFile, name, err))
		return nil
	}
	full, red := deps("pre-push"), deps("pre-push-red")
	if len(bad) != 0 {
		return bad
	}
	for _, m := range goMembers {
		if !slices.Contains(full, m) {
			bad = append(bad, fmt.Sprintf("%s: pre-push does not run %s, one of the two Go members the red tier is the push tier without", taskfileFile, m))
		}
	}
	seen := map[string]bool{}
	for _, m := range red {
		if m == redPlugins {
			m = hardPlugins
		} else if m == hardPlugins {
			bad = append(bad, fmt.Sprintf("%s: pre-push-red runs %s, which a red/ push runs as %s", taskfileFile, hardPlugins, redPlugins))
			continue
		}
		switch {
		case seen[m]:
			bad = append(bad, fmt.Sprintf("%s: pre-push-red names %s twice", taskfileFile, m))
		case slices.Contains(goMembers, m):
			bad = append(bad, fmt.Sprintf("%s: pre-push-red runs %s, which a red/ push leaves to CI", taskfileFile, m))
		case !slices.Contains(full, m):
			bad = append(bad, fmt.Sprintf("%s: pre-push-red runs %s, which pre-push does not: the red tier is pre-push less the two Go members, no more", taskfileFile, m))
		}
		seen[m] = true
	}
	for _, m := range full {
		if !slices.Contains(goMembers, m) && !seen[m] {
			bad = append(bad, fmt.Sprintf("%s: pre-push-red drops %s: it drops %s alone, and every leak and form member holds on a red/ push", taskfileFile, m, strings.Join(goMembers, " and ")))
		}
	}
	return bad
}

// workflowProblems holds test.yml's text to the red trigger: a push to main or to a branch under red/
// runs it, and a red/ push runs the Linux leg alone.
func workflowProblems(workflow string) []string {
	var bad []string
	push, err := block(workflow, "  push:")
	if err == nil {
		var branches []string
		if branches, err = items(push, "branches"); err == nil {
			for _, b := range []string{"main", "red/**"} {
				if !slices.Contains(branches, b) {
					bad = append(bad, fmt.Sprintf("%s: a push to %s does not run the tests: the push trigger's branches are %v", testWorkflow, b, branches))
				}
			}
		}
	}
	if err != nil {
		bad = append(bad, fmt.Sprintf("%s: the push trigger: %v", testWorkflow, err))
	}
	for _, want := range []string{redOSPR, redMacOS} {
		key, _, _ := strings.Cut(want, ":")
		var lines []string
		for _, l := range strings.Split(workflow, "\n") {
			if s := strings.TrimSpace(l); strings.HasPrefix(s, key+":") {
				lines = append(lines, s)
			}
		}
		switch {
		case len(lines) != 1:
			bad = append(bad, fmt.Sprintf("%s holds %d %s lines, not the call's one", testWorkflow, len(lines), key))
		case !strings.HasPrefix(lines[0], want):
			bad = append(bad, fmt.Sprintf("%s: the %s line does not open with the red leg, %q: a red/ push runs the Linux leg alone, and spends no macOS runner", testWorkflow, key, want))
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

// TestTheRedTierIsThePushTierLessTheGoMembers holds Taskfile.yml's pre-push-red to pre-push less
// go-tests and go-tests-alone, exactly. Each plant is red: a leak or form member dropped, a Go member
// or a member pre-push lacks added, a member twice, pre-push without a Go member, and no red tier.
func TestTheRedTierIsThePushTierLessTheGoMembers(t *testing.T) {
	t.Parallel()
	holdsWithPlants(t, taskfileFile, tierProblems, map[string]redPlant{
		"secrets dropped":                   {"go-work-exact, secrets, secrets-staged", "go-work-exact, secrets-staged", "pre-push-red drops secrets"},
		"pins dropped":                      {"[pins, no-python, gragas-state, no-replace, go-work-exact, secrets", "[no-python, gragas-state, no-replace, go-work-exact, secrets", "pre-push-red drops pins"},
		"go-tests added":                    {"go-work-exact, secrets,", "go-work-exact, go-tests, secrets,", "pre-push-red runs go-tests, which a red/ push leaves to CI"},
		"a member pre-push lacks":           {"go-work-exact, secrets,", "go-work-exact, names, secrets,", "pre-push-red runs names, which pre-push does not"},
		"a member twice":                    {"go-work-exact, secrets,", "go-work-exact, secrets, secrets,", "pre-push-red names secrets twice"},
		"pre-push without go-tests-alone":   {"go-tests, go-tests-alone, secrets", "go-tests, secrets", "pre-push does not run go-tests-alone"},
		"plugins-red put back to plugins":   {"secrets-plants, plugins-red, plugins-plants", "secrets-plants, plugins, plugins-plants", "pre-push-red runs plugins, which a red/ push runs as plugins-red"},
		"plugins dropped from the red tier": {"secrets-plants, plugins-red, plugins-plants", "secrets-plants, plugins-plants", "pre-push-red drops plugins"},
		"no red tier":                       {"  pre-push-red:", "  pre-push-light:", `task pre-push-red: no line "  pre-push-red:"`},
	})
}

// TestARedPushRunsTheTestsOnLinuxAlone holds test.yml to the red trigger: a push to red/** runs it, and
// its call of go-lib.yml runs the Linux leg alone on a push. Each plant is red: the trigger on main alone,
// no red leg, a red leg that adds a system, and macOS on a push or left to go-lib's default.
func TestARedPushRunsTheTestsOnLinuxAlone(t *testing.T) {
	t.Parallel()
	holdsWithPlants(t, testWorkflow, workflowProblems, map[string]redPlant{
		"main alone":            {"branches: [main, 'red/**']", "branches: [main]", "a push to red/** does not run the tests"},
		"no red leg":            {`github.event_name == 'push' && '["ubuntu-latest"]' || `, "", "the os-pr line does not open with the red leg"},
		"a wider red leg":       {`'push' && '["ubuntu-latest"]'`, `'push' && '["ubuntu-latest", "windows-latest"]'`, "the os-pr line does not open with the red leg"},
		"macOS on a push":       {`'push' && 'never'`, `'push' && 'always'`, "the macos line does not open with the red leg"},
		"macOS left to default": {`github.event_name == 'push' && 'never' || `, "", "the macos line does not open with the red leg"},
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
