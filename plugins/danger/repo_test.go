package main

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// git runs git in dir with no config of this machine's.
func git(t *testing.T, dir string, in []byte, args ...string) string {
	t.Helper()
	// The clean environment passes on none of this process's GIT_ variables.
	r := testkit.Program(testkit.GitPath(t)).Dir(dir).
		Env("HOME="+dir, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1").
		RunInput(string(in), args...)
	if r.Code != 0 {
		t.Fatalf("git %v: exit %d\n%s", args, r.Code, r.Out())
	}
	return r.Out()
}

// made runs the planned git steps in an empty folder and gives it, with what they printed as the run's results.
func made(t *testing.T, stream []byte) (string, []wire.Result) {
	t.Helper()
	dir := testkit.TempDir(t)
	var have []wire.Result
	for i, step := range gitSteps(stream) {
		var in []byte
		if step.Run.Stdin != nil {
			in = step.Run.Stdin.Raw()
		}
		exit, out := 0, git(t, dir, in, step.Run.Argv...)
		have = append(have, wire.Result{Round: gitRound, Step: i, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(out)}})
	}
	return dir, have
}

// TestGitMakesTheExamplesRepository: the two commits are there whole, under the names the plugin computes, with
// folders and an added file, and a content that reads like a command of the stream stays content.
func TestGitMakesTheExamplesRepository(t *testing.T) {
	command := "new\ndone\ncommit refs/heads/other\ndata 3\nM 100644 inline z\n"
	before := map[string]string{"package.json": "old\n", "a/b.txt": "b\n", "a.txt": "a\n"}
	after := map[string]string{"package.json": command, "a/b.txt": "b\n", "a.txt": "a\n", "a-new": "n"}
	stream, base, head, err := repository(before, after)
	if err != nil {
		t.Fatal(err)
	}
	dir, have := made(t, stream)
	if why := notMade(have, dir, base, head); why != "" {
		t.Fatal(why)
	}
	git(t, dir, nil, "fsck", "--strict", "--full")
	if got, want := git(t, dir, nil, "diff", "--name-status", base+"...HEAD"), "A\ta-new\nM\tpackage.json\n"; got != want {
		t.Errorf("the difference is %q, want %q", got, want)
	}
	if got := git(t, dir, nil, "show", base+":package.json"); got != "old\n" {
		t.Errorf("the base holds %q", got)
	}
	if got := git(t, dir, nil, "show", "HEAD:package.json"); got != command {
		t.Errorf("the head holds %q", got)
	}
	if got := git(t, dir, nil, "for-each-ref", "--format=%(refname)"); strings.TrimSpace(got) != "refs/heads/main" {
		t.Errorf("the refs are %q", got)
	}
}

// TestAnExampleHoldsNoFileOfGits: nothing an example names is read by git as its own.
func TestAnExampleHoldsNoFileOfGits(t *testing.T) {
	for _, path := range []string{".git/config", "a/.GitAttributes", ".gitmodules", `a\.git\hooks\x`, ".git. /config", "GIT~1/config"} {
		if _, _, _, err := repository(map[string]string{}, map[string]string{path: "x"}); err == nil {
			t.Errorf("%s is placed", path)
		}
	}
	if _, _, _, err := repository(map[string]string{}, map[string]string{".github/x.yml": "x", ".gitignore": "y"}); err != nil {
		t.Errorf("an ordinary file is refused: %v", err)
	}
}
