package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
	stub := t.TempDir()
	node := "#!/bin/sh\nprintf 'ran %s %s\\n' \"$DANGER_DISABLE_TRANSPILATION\" \"$*\"\n"
	if err := os.WriteFile(filepath.Join(stub, "node"), []byte(node), 0o700); err != nil { //nolint:gosec // the stand-in is run
		t.Fatal(err)
	}
	base := slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "GIT_") })
	base = append(base, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@invalid",
		"GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@invalid", "PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	type repo struct {
		dir, first, second string
		git                func(args ...string) string
	}
	// made is a repository whose HEAD changes two files on a first commit; no ref names the remote's main.
	made := func(t *testing.T) repo {
		t.Helper()
		r := repo{dir: t.TempDir()}
		r.git = func(args ...string) string {
			cmd := exec.Command(git, args...)
			cmd.Dir, cmd.Env = r.dir, base
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("git %q: %v", args, err)
			}
			return strings.TrimSpace(string(out))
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
	run := func(r repo, env ...string) (string, error) {
		cmd := exec.Command(sh, "-c", script(map[string]ruleSetting{"supply.bumps.1": {Level: "error"}}))
		cmd.Dir, cmd.Env = r.dir, append(slices.Clone(base), env...)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	good := made(t)
	good.git("update-ref", "refs/remotes/origin/main", good.first)
	// A tag and a local branch of that name, both at the head, do not become the base.
	good.git("update-ref", "refs/tags/origin/main", good.second)
	good.git("update-ref", "refs/heads/origin/main", good.second)
	want := "ran true node_modules/danger/distribution/commands/danger.js local --base " + good.first +
		" --failOnErrors --dangerfile .gragas/presets/danger/dangerfile.js\n"
	if out, err := run(good); err != nil || out != want {
		t.Errorf("%v %q, want %q", err, out, want)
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
		out, err := run(c.r, c.env...)
		if err == nil || !strings.Contains(out, c.why) || strings.Contains(out, "ran ") {
			t.Errorf("%s: %v %q, want %q and no run", name, err, out, c.why)
		}
	}
}
