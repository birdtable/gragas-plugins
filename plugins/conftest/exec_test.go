package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-testkit"
)

// found is where the program name is, and fails t where there is none.
func found(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// stubs writes stand-ins into a folder of their own: each name there is the testdata/stubs file it is given.
func stubs(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := testkit.TempDir(t)
	for name, from := range files {
		text, err := os.ReadFile(filepath.Join("testdata", "stubs", from))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), text, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// childEnv is what a run gets beside the clean environment: git with no configuration but its repository's, and a
// PATH that starts with stub.
func childEnv(stub string, more ...string) []string {
	return append([]string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"PATH=" + stub + string(os.PathListSeparator) + os.Getenv("PATH")}, more...)
}

// runIn runs the program at path in dir. err is set for a code other than 0; a program that did not run to an end
// fails t.
func runIn(t *testing.T, path, dir string, env []string, args ...string) (testkit.Result, error) {
	t.Helper()
	r := testkit.Program(path).Dir(dir).Env(env...).Run(args...)
	if r.Code < 0 {
		t.Fatalf("%s %q: %s", path, args, r.Stderr)
	}
	if r.Code != 0 {
		return r, fmt.Errorf("exit status %d", r.Code)
	}
	return r, nil
}

// remove takes the file name out of the folder dir.
func remove(t *testing.T, dir, name string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := confine.Remove(root, name); err != nil {
		t.Fatal(err)
	}
}
