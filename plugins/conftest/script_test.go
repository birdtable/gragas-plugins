package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestTheScriptHandsConftestEveryNameWhole runs the built script with sh and git over an index, and a stand-in for
// Conftest that prints what it was handed.
func TestTheScriptHandsConftestEveryNameWhole(t *testing.T) {
	t.Parallel()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, program), []byte("#!/bin/sh\nwhile [ \"$1\" != -- ]; do shift; done\nshift\nfor n; do printf '<%s>\\n' \"$n\"; done\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	// run makes a repository whose index holds the names, and runs the script in it.
	run := func(t *testing.T, path string, folders []string, names ...string) (string, error) {
		t.Helper()
		dir := t.TempDir()
		env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		in := func(args ...string) string {
			cmd := exec.Command(git, args...)
			cmd.Dir, cmd.Env = dir, env
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("git %q: %v", args, err)
			}
			return strings.TrimSpace(string(out))
		}
		in("init", "--quiet")
		blob := in("hash-object", "-w", "--stdin")
		for _, n := range names {
			in("update-index", "--add", "--cacheinfo", "100644,"+blob+","+n)
		}
		for _, f := range folders {
			if err := os.MkdirAll(filepath.Join(dir, f), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		// Files that a shell's pattern of another name would find.
		for _, f := range []string{"i/page.tsx", "x", "y"} {
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, builtScript), []byte(script("made by us", []string{"a"})), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(sh, builtScript)
		cmd.Dir, cmd.Env = dir, append(env, "PATH="+path)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	path := stub + string(os.PathListSeparator) + os.Getenv("PATH")
	names := []string{"--no-fail", "-", "[id]/page.tsx", "i/page.tsx", "x y", "x", "y", "é.yml", "*"}
	out, err := run(t, path, nil, names...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := strings.Split(strings.TrimSpace(strings.ReplaceAll(out, "\r", "")), "\n")
	want := make([]string, len(names))
	for i, n := range names {
		want[i] = "<./" + n + ">"
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("conftest was handed %q, want %q", got, want)
	}
	for name, c := range map[string]struct {
		path    string
		folders []string
		names   []string
		why     string
	}{
		"no file":                {path, nil, nil, "names no file"},
		"a line's end in a name": {path, nil, []string{"ok", "a\nb"}, "quotes a file name"},
		"a quote in a name":      {path, nil, []string{"ok", `a"b`}, "quotes a file name"},
		"a folder on the list":   {path, []string{"sub"}, []string{"ok", "sub"}, "is a folder"},
		"no git":                 {stub, nil, []string{"ok"}, "git"},
	} {
		out, err := run(t, c.path, c.folders, c.names...)
		if err == nil || !strings.Contains(out, c.why) || strings.Contains(out, "<./") {
			t.Errorf("%s: %v, %q, want %q and no run", name, err, out, c.why)
		}
	}
}
