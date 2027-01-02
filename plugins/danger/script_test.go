package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// TestTheScriptStartsDangerOverTheRemotesMain runs the script with sh and git, and a stand-in for node that prints what
// it was handed.
func TestTheScriptStartsDangerOverTheRemotesMain(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("did not run: no sh on the PATH")
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("did not run: no git on the PATH")
	}
	stub := testkit.TempDir(t)
	node := "#!/bin/sh\nprintf 'ran %s %s\\n' \"$DANGER_DISABLE_TRANSPILATION\" \"$*\"\n"
	if err := os.WriteFile(filepath.Join(stub, "node"), []byte(node), 0o700); err != nil { //nolint:gosec // the stand-in is run
		t.Fatal(err)
	}
	// The clean environment passes on none of this process's GIT_ variables.
	base := []string{"HOME=" + stub, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@invalid",
		"GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@invalid", "PATH=" + stub + string(os.PathListSeparator) + os.Getenv("PATH")}
	type repo struct {
		dir, first, second string
		git                func(args ...string) string
	}
	// made is a repository whose HEAD changes two files on a first commit; no ref names the remote's main.
	made := func(t *testing.T) repo {
		t.Helper()
		r := repo{dir: testkit.TempDir(t)}
		r.git = func(args ...string) string {
			got := testkit.Program(git).Dir(r.dir).Env(base...).Run(args...)
			if got.Code != 0 {
				t.Fatalf("git %q: exit %d, %s", args, got.Code, got.Out())
			}
			return strings.TrimSpace(got.Stdout)
		}
		write := func(text string) {
			for _, n := range []string{"a.json", "b.txt"} {
				if err := os.WriteFile(filepath.Join(r.dir, n), []byte(text+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r.git("add", "a.json", "b.txt")
		}
		r.git("init", "--quiet")
		write("1")
		r.first = r.git("commit-tree", "-m", "1", r.git("write-tree"))
		write("2")
		r.second = r.git("commit-tree", "-m", "2", "-p", r.first, r.git("write-tree"))
		r.git("update-ref", "HEAD", r.second)
		return r
	}
	run := func(r repo, env ...string) testkit.Result {
		return testkit.Program(sh).Dir(r.dir).Env(base...).Env(env...).
			Run("-c", script(map[string]ruleSetting{"supply.bumps.1": {Level: "error"}}))
	}
	good := made(t)
	good.git("update-ref", "refs/remotes/origin/main", good.first)
	// A tag and a local branch of that name, both at the head, do not become the base.
	good.git("update-ref", "refs/tags/origin/main", good.second)
	good.git("update-ref", "refs/heads/origin/main", good.second)
	want := "ran true node_modules/danger/distribution/commands/danger.js local --base " + good.first +
		" --failOnErrors --dangerfile .gragas/presets/danger/dangerfile.js\n"
	if r := run(good); r.Code != 0 || r.Out() != want {
		t.Errorf("exit %d, %q, want %q", r.Code, r.Out(), want)
	}
	lone := made(t)
	lone.git("update-ref", "refs/remotes/origin/main", lone.git("commit-tree", "-m", "other", lone.git("write-tree")))
	hidden := made(t)
	hidden.git("update-ref", "refs/remotes/origin/main", hidden.first)
	if err := os.WriteFile(filepath.Join(hidden.dir, ".git", "info", "attributes"), []byte("*.json diff=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	set := func(key string) []string {
		return []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=" + key, "GIT_CONFIG_VALUE_0=true"}
	}
	for name, c := range map[string]struct {
		r   repo
		env []string
		why string
	}{
		"no remote's main":              {made(t), nil, "no merge base"},
		"no common commit":              {lone, nil, "no merge base"},
		"diff.external":                 {good, set("diff.external"), "external diff"},
		"GIT_EXTERNAL_DIFF":             {good, []string{"GIT_EXTERNAL_DIFF=true"}, "external diff"},
		"a program for some files only": {hidden, set("diff.x.command"), "external diff"},
		"a text converter":              {hidden, set("diff.x.textconv"), "text converter"},
	} {
		r := run(c.r, c.env...)
		if r.Code == 0 || !strings.Contains(r.Out(), c.why) || strings.Contains(r.Out(), "ran ") {
			t.Errorf("%s: exit %d, %q, want %q and no run", name, r.Code, r.Out(), c.why)
		}
	}
}
