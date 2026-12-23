package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// shardFuncs are the two functions of gate/plugins.sh that say how many shards there are and which holds a bundle.
var shardFuncs = []*regexp.Regexp{
	regexp.MustCompile(`(?ms)^shard_count\(\) \{$.*?^\}$`),
	regexp.MustCompile(`(?ms)^shard_bundles\(\) \{$.*?^\}$`),
}

var (
	// shardSet is a shard a task of Taskfile.yml runs.
	shardSet = regexp.MustCompile(`PLUGINS_SHARD=([0-9]+) `)
	// timeRow is a row of gate/shard-times.txt.
	timeRow = regexp.MustCompile(`^[a-z0-9-]+/[0-9]+\.[0-9]+\.[0-9]+ [1-9][0-9]*$`)
)

// TestEveryBundleIsInOneShard runs gate/plugins.sh's own shard_count and shard_bundles, with gate/shard-times.txt, for
// the shards Taskfile.yml's tasks set, over the repository's bundles and two the table has no row for: each is dealt to
// one of those shards, once. Risk: a bundle no job builds or tests, with every job green. Planted failures: a shard no
// task runs, a bundle without a row left out, and a bundle two shards take.
func TestEveryBundleIsInOneShard(t *testing.T) {
	t.Parallel()
	script := strings.ReplaceAll(read(t, "gate/plugins.sh"), "\r\n", "\n")
	taskfile := read(t, "Taskfile.yml")
	times := strings.ReplaceAll(read(t, "gate/shard-times.txt"), "\r\n", "\n")
	for _, line := range strings.Split(strings.TrimSpace(times), "\n") {
		if !strings.HasPrefix(line, "#") && !timeRow.MatchString(line) {
			t.Errorf("gate/shard-times.txt: %q is no <name>/<version> <seconds>", line)
		}
	}
	manifests, err := filepath.Glob(filepath.FromSlash("../../plugins/*/*/manifest.json"))
	if err != nil || len(manifests) == 0 {
		t.Fatalf("no bundle found: %v", err)
	}
	bundles := []string{"eslint/99.0.0", "unlisted/1.0.0"}
	for _, m := range manifests {
		version := filepath.Dir(m)
		bundles = append(bundles, filepath.Base(filepath.Dir(version))+"/"+filepath.Base(version))
	}
	if p := shardProblems(t, script, taskfile, times, bundles); len(p) != 0 {
		t.Fatalf("the shards: %s", strings.Join(p, "; "))
	}
	for name, plant := range map[string][4]string{
		"a shard no task runs":           {"", "", "PLUGINS_SHARD=5 ", "PLUGINS_SHARD=4 "},
		"a bundle without a row is lost": {"if (best == want) print", "if (best == want && (name[i] in row)) print", "", ""},
		"a bundle two shards take":       {"if (best == want) print", "if (best == want || i == 1) print", "", ""},
	} {
		s, f := strings.Replace(script, plant[0], plant[1], 1), strings.Replace(taskfile, plant[2], plant[3], 1)
		if s == script && f == taskfile {
			t.Fatalf("plant %q changes nothing", name)
		}
		if len(shardProblems(t, s, f, times, bundles)) == 0 {
			t.Errorf("plant %q: judged sound", name)
		}
	}
}

// shardProblems names each bundle that the Taskfile's shards do not take exactly once.
func shardProblems(t *testing.T, script, taskfile, times string, bundles []string) []string {
	t.Helper()
	var run strings.Builder
	for _, re := range shardFuncs {
		fn := re.FindString(script)
		if fn == "" {
			return []string{"gate/plugins.sh has no " + re.String()}
		}
		run.WriteString(fn + "\n")
	}
	var shards []string
	for _, m := range shardSet.FindAllStringSubmatch(taskfile, -1) {
		shards = append(shards, m[1])
	}
	dir := t.TempDir()
	for file, text := range map[string]string{"Taskfile.yml": taskfile, "times": times, "bundles": strings.Join(bundles, "\n") + "\n"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run.WriteString("of=$(shard_count Taskfile.yml)\nfor s in " + strings.Join(shards, " ") +
		"; do shard_bundles times \"$s\" \"$of\" < bundles; done\n")
	cmd := exec.CommandContext(t.Context(), "sh")
	cmd.Dir, cmd.Stdin = dir, strings.NewReader(run.String())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sh: %v: %s", err, out)
	}
	taken := strings.Fields(string(out))
	var problems []string
	for _, b := range bundles {
		n := 0
		for _, got := range taken {
			if got == b {
				n++
			}
		}
		if n != 1 {
			problems = append(problems, b+" is not taken exactly once")
		}
	}
	if len(taken) > 0 && slices.ContainsFunc(taken, func(got string) bool { return !slices.Contains(bundles, got) }) {
		problems = append(problems, "a shard takes what is no bundle")
	}
	return problems
}
