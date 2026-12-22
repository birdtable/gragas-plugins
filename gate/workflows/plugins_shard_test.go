package workflows

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// shardFuncs are the two functions of gate/plugins.sh that say how many shards there are and which holds a bundle.
var shardFuncs = []*regexp.Regexp{
	regexp.MustCompile(`(?ms)^shard_count\(\) \{$.*?^\}$`),
	regexp.MustCompile(`(?ms)^shard_takes\(\) \{$.*?^\}$`),
}

// shardSet is a shard a task of Taskfile.yml runs.
var shardSet = regexp.MustCompile(`PLUGINS_SHARD=([0-9]+) `)

// TestEveryBundleIsInOneShard runs gate/plugins.sh's own shard_count and shard_takes for the shards Taskfile.yml's
// tasks set, over three rounds of bundle numbers: each bundle is taken by one of those shards, once. Risk: a bundle
// no job builds or tests, with every job green. Planted failures: a shard no task runs, and shards dealt over one
// more than are run.
func TestEveryBundleIsInOneShard(t *testing.T) {
	t.Parallel()
	script := strings.ReplaceAll(read(t, "gate/plugins.sh"), "\r\n", "\n")
	taskfile := read(t, "Taskfile.yml")
	if p := shardProblems(t, script, taskfile); len(p) != 0 {
		t.Fatalf("the shards: %s", strings.Join(p, "; "))
	}
	for name, plant := range map[string][4]string{
		"a shard no task runs": {"", "", "PLUGINS_SHARD=5 ", "PLUGINS_SHARD=4 "},
		"one shard too many":   {"% $3 + 1", "% ($3 + 1) + 1", "", ""},
	} {
		s, f := strings.Replace(script, plant[0], plant[1], 1), strings.Replace(taskfile, plant[2], plant[3], 1)
		if s == script && f == taskfile {
			t.Fatalf("plant %q changes nothing", name)
		}
		if len(shardProblems(t, s, f)) == 0 {
			t.Errorf("plant %q: judged sound", name)
		}
	}
}

// shardProblems names each bundle number that the Taskfile's shards do not take exactly once.
func shardProblems(t *testing.T, script, taskfile string) []string {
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
	file := filepath.Join(t.TempDir(), "Taskfile.yml")
	if err := os.WriteFile(file, []byte(taskfile), 0o600); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&run, "of=$(shard_count '%s')\ni=1\nwhile [ \"$i\" -le $((3 * of)) ]; do\n  n=0\n  for s in %s; do\n"+
		"    if shard_takes \"$i\" \"$s\" \"$of\"; then n=$((n+1)); fi\n  done\n  echo \"$i $n\"\n  i=$((i+1))\ndone\n",
		filepath.ToSlash(file), strings.Join(shards, " "))
	cmd := exec.CommandContext(t.Context(), "sh")
	cmd.Stdin = strings.NewReader(run.String())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sh: %v: %s", err, out)
	}
	lines := strings.Fields(string(out))
	if len(lines) < 6 || len(lines)%2 != 0 {
		t.Fatalf("sh printed %q, not lines of a bundle number and a count", out)
	}
	var problems []string
	for i := 0; i < len(lines); i += 2 {
		if lines[i+1] != "1" {
			problems = append(problems, fmt.Sprintf("bundle %s is taken %s times", lines[i], lines[i+1]))
		}
	}
	return problems
}
