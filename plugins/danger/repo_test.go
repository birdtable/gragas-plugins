package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// git runs git on a repository placed as a plan gives it, with no config of this machine's.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// TestGitReadsThePlacedRepository: the two commits are there whole, with folders, an added and a removed file.
func TestGitReadsThePlacedRepository(t *testing.T) {
	files, base, err := repository(
		map[string]string{"package.json": "old\n", "a/b.txt": "b\n", "a.txt": "a\n", "gone": "g\n"},
		map[string]string{"package.json": "new\n", "a/b.txt": "b\n", "a.txt": "a\n", "a-new": "n\n"})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range files {
		at := filepath.Join(dir, filepath.FromSlash(f.Path))
		if err := os.MkdirAll(filepath.Dir(at), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, f.Data.Raw(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "fsck", "--strict", "--full")
	if got, want := git(t, dir, "diff", "--name-status", base+"...HEAD"), "A\ta-new\nD\tgone\nM\tpackage.json\n"; got != want {
		t.Errorf("the difference is %q, want %q", got, want)
	}
	if got := git(t, dir, "show", base+":package.json"); got != "old\n" {
		t.Errorf("the base holds %q", got)
	}
	if got := git(t, dir, "show", "HEAD:a/b.txt"); got != "b\n" {
		t.Errorf("the head holds %q", got)
	}
}

// TestAnExampleHoldsNoFileOfGits: nothing an example names is read by git as its own.
func TestAnExampleHoldsNoFileOfGits(t *testing.T) {
	for _, path := range []string{".git/config", "a/.GitAttributes", ".gitmodules", `a\.git\hooks\x`, ".git. /config", "GIT~1/config"} {
		if _, _, err := repository(map[string]string{}, map[string]string{path: "x"}); err == nil {
			t.Errorf("%s is placed", path)
		}
	}
	if _, _, err := repository(map[string]string{}, map[string]string{".github/x.yml": "x", ".gitignore": "y"}); err != nil {
		t.Errorf("an ordinary file is refused: %v", err)
	}
}
