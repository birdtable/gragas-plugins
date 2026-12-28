package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// judgeFuncs are the functions of gate/plugins.sh that say what a `plugin test` document makes of a bundle.
var judgeFuncs = []string{"red_skips", "unpassed", "judge", "base_commit"}

// TestANewVersionThatIsNotReadyIsRed runs gate/plugins.sh's own judge over made documents, in a repository whose
// origin/main holds one version folder. Risk: a check that did not run goes by under one line, with the job green.
// Planted failures: a new folder left green, and a released folder or one the base holds turned red.
func TestANewVersionThatIsNotReadyIsRed(t *testing.T) {
	t.Parallel()
	for _, tool := range []string{"sh", "jq", "git"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("no %s here", tool)
		}
	}
	script := strings.ReplaceAll(read(t, "gate/plugins.sh"), "\r\n", "\n")
	funcs := ""
	for _, name := range judgeFuncs {
		fn := regexp.MustCompile(`(?ms)^` + name + `\(\) \{$.*?^\}$`).FindString(script)
		if fn == "" {
			t.Fatalf("gate/plugins.sh has no %s", name)
		}
		funcs += fn + "\n"
	}
	tmp := t.TempDir()
	dir := t.TempDir()
	// No GIT_ variable of the caller's: with GIT_DIR, git -C would work on the caller's repository.
	var env []string
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			env = append(env, v)
		}
	}
	env = append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	write := func(path, data string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "plugins", "a", "1.0.0", "plugin.json"), "{}")
	for _, argv := range [][]string{
		{"init", "-q", "-b", "main"}, {"add", "-A"},
		{"-c", "user.name=plant", "-c", "user.email=plant@example.org", "-c", "core.hooksPath=", "commit", "-q", "-m", "base"},
		{"update-ref", "refs/remotes/origin/main", "HEAD"},
	} {
		git := exec.Command("git", append([]string{"-C", dir}, argv...)...)
		git.Env = env
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", argv, err, out)
		}
	}
	// The root as git itself prints it, which base_commit holds it to: on Windows that is not the form Go gives.
	top := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")
	top.Env = env
	printed, err := top.Output()
	if err != nil {
		t.Fatalf("git rev-parse --show-toplevel: %v", err)
	}
	root := strings.TrimSpace(string(printed))
	// A file, not sh -c: Windows would pass the script as one quoted command line.
	judging := filepath.Join(tmp, "judge.sh")
	write(judging, "set -eu\n"+funcs+`root="$1" tmp="$2" bad=0; judge "$3" a/v1 "$4" "$5"; echo "bad=$bad"`+"\n")
	const notRun = `{"checks":[{"n":1,"name":"one","status":"passed"},{"n":6,"name":"each request passes its schema",` +
		`"status":"not run","what":["testdata/cases holds no case"]},{"n":13,"name":"steps","status":"not asked","what":["no plan"]}]}`
	const skipLine = `: C6 not run: each request passes its schema: testdata/cases holds no case`
	const askedOnly = `{"checks":[{"n":13,"name":"steps","status":"not asked","what":["no plan"]}]}`
	for name, c := range map[string]struct {
		ref, released, rc, doc, want string
		red                          bool
	}{
		"a new folder":            {"plugins/a/2.0.0", "0", "4", notRun, skipLine, true},
		"a folder the base holds": {"plugins/a/1.0.0", "0", "4", notRun, skipLine, false},
		"a released folder":       {"plugins/a/2.0.0", "1", "4", notRun, skipLine, false},
		"not asked alone":         {"plugins/a/2.0.0", "0", "0", askedOnly, ": C13 not asked: steps: no plan", false},
		"no document":             {"plugins/a/2.0.0", "1", "4", "broken", "holds no checks", true},
		"a failed check":          {"plugins/a/1.0.0", "1", "1", `{"checks":[{"n":18,"name":"r","status":"failed"}]}`, ": C18 failed: r", true},
	} {
		write(filepath.Join(tmp, "doc"), c.doc)
		write(filepath.Join(tmp, "err"), "")
		run := exec.Command("sh", filepath.ToSlash(judging), root, filepath.ToSlash(tmp), c.ref, c.released, c.rc)
		run.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.ToSlash(tmp)}
		out, err := run.CombinedOutput()
		red := strings.Contains(string(out), "bad=1")
		if err != nil || red != c.red || !strings.Contains(string(out), c.want) {
			t.Errorf("%s: %v, red %v, want %v and %q:\n%s", name, err, red, c.red, c.want, out)
		}
	}
}
