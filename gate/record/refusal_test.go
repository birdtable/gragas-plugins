package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRecordRefusesOffAHostedRunner: the record job approves the plugin it records, so record stops before it
// reads a plan or a folder unless a GitHub-hosted runner runs it. Every program on the PATH here is a fake
// that leaves a mark and fails, so no gragas can start even with the refusal gone.
func TestRecordRefusesOffAHostedRunner(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "started")
	fakes := t.TempDir()
	for _, name := range []string{"sh", "go", "git", "npm", "node", "gragas"} {
		script := "#!/bin/sh\necho " + name + " >>'" + filepath.ToSlash(mark) + "'\nexit 1\n"
		if err := os.WriteFile(filepath.Join(fakes, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	root := tree(t, nil)
	tmp := t.TempDir()
	t.Setenv("PATH", fakes)
	t.Setenv("TMPDIR", tmp)
	for name, env := range map[string]struct{ actions, runner string }{
		"neither set":       {"", ""},
		"actions alone":     {"true", ""},
		"runner alone":      {"", "github-hosted"},
		"a self-hosted one": {"true", "self-hosted"},
		"actions not true":  {"1", "github-hosted"},
	} {
		t.Setenv("GITHUB_ACTIONS", env.actions)
		t.Setenv("RUNNER_ENVIRONMENT", env.runner)
		out := filepath.Join(t.TempDir(), "out")
		// The sound tree's plugin, and one with no folder: the refusal comes before either is looked up.
		for _, plugin := range []string{"a", "b"} {
			err := record(root, plugin, out)
			if err == nil || !strings.Contains(err.Error(), "runs on a GitHub-hosted runner alone") {
				t.Errorf("%s, plugin %s: got %v, want the refusal", name, plugin, err)
			}
		}
		err := writeLock(root, "t", "2000-01-01T00:00:00Z", out, time.Now(), npm)
		if err == nil || !strings.Contains(err.Error(), "runs on a GitHub-hosted runner alone") {
			t.Errorf("%s, the lock: got %v, want the refusal", name, err)
		}
		if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the out folder was written: %v", name, err)
		}
	}
	if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
		t.Errorf("the temp folder holds %v %v, want nothing", left, err)
	}
	if got, err := os.ReadFile(mark); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a program was started: %q %v", got, err)
	}
}
