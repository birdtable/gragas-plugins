package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestLockWritesTheTwoFiles: the lock mode resolves tools/<tool>/package.json alone, in a folder of its
// own, so a lock or an .npmrc standing beside it decides nothing, and puts the two files in out.
func TestLockWritesTheTwoFiles(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("RUNNER_ENVIRONMENT", "github-hosted")
	root := tree(t, map[string]string{
		"tools/t/package.json": "{}", "tools/t/package-lock.json": "old", "tools/t/.npmrc": "registry=x",
	})
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	out := filepath.Join(t.TempDir(), "out")
	var got []string
	err := writeLock(root, "t", "2026-06-13T12:00:00Z", out, now, func(dir string, args ...string) error {
		got = args
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 1 || entries[0].Name() != "package.json" {
			t.Errorf("npm runs beside %v %v, want package.json alone", entries, err)
		}
		return os.WriteFile(filepath.Join(dir, "package-lock.json"), []byte("new"), 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund",
		"--before=2026-06-13T12:00:00Z", "--registry=" + registry,
	}
	if !slices.Equal(got, want) {
		t.Errorf("npm got %q, want %q", got, want)
	}
	for name, content := range map[string]string{"package.json": "{}", "package-lock.json": "new"} {
		if b, err := os.ReadFile(filepath.Join(out, name)); err != nil || string(b) != content {
			t.Errorf("out/%s holds %q %v, want %q", name, b, err, content)
		}
	}
}

// TestLockRefuses: a cut-off younger than 7 days, one that is no time, and a name that is no folder of
// tools/ each stop the run before npm.
func TestLockRefuses(t *testing.T) {
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("RUNNER_ENVIRONMENT", "github-hosted")
	root := tree(t, map[string]string{"tools/t/package.json": "{}", "tools/x.mod": "m"})
	now := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct{ tool, before, want string }{
		"a second too young": {"t", "2026-06-13T12:00:01Z", "younger than 7 days"},
		"tomorrow":           {"t", "2026-06-21T00:00:00Z", "younger than 7 days"},
		"young in a zone":    {"t", "2026-06-13T11:00:00-02:00", "younger than 7 days"},
		"no time":            {"t", "last week", "RFC 3339"},
		"a date alone":       {"t", "2026-06-01", "RFC 3339"},
		"no such folder":     {"u", "2026-06-01T00:00:00Z", "no folder of tools/"},
		"a file":             {"x.mod", "2026-06-01T00:00:00Z", "no folder of tools/"},
		"a way out":          {"../tools/t", "2026-06-01T00:00:00Z", "no folder of tools/"},
	} {
		out := filepath.Join(t.TempDir(), "out")
		err := writeLock(root, c.tool, c.before, out, now, func(string, ...string) error {
			t.Errorf("%s: npm ran", name)
			return nil
		})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
		if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the out folder was written: %v", name, err)
		}
	}
}
