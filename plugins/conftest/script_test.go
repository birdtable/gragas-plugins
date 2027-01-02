package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// TestTheScriptHandsConftestEveryNameWhole runs the built script with sh and git over an index, and a stand-in for
// Conftest that prints what it was handed.
func TestTheScriptHandsConftestEveryNameWhole(t *testing.T) {
	t.Parallel()
	sh, git := found(t, "sh"), found(t, "git")
	stub := stubs(t, map[string]string{program: "names-conftest"})
	// run makes a repository whose index holds the names, and runs the script in it.
	run := func(t *testing.T, path string, folders []string, names ...string) (string, error) {
		t.Helper()
		dir := testkit.TempDir(t)
		env := childEnv(stub)
		in := func(args ...string) string {
			r, err := runIn(t, git, dir, env, args...)
			if err != nil {
				t.Fatalf("git %q: %v\n%s", args, err, r.Stderr)
			}
			return strings.TrimSpace(r.Stdout)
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
		for _, f := range []string{"i/page.json", "x.yml", "y.yml"} {
			if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(f)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, f), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, builtScript), []byte(script("made by us", []scripted{{name: "a", patterns: []string{"**/*.json", "**/*.yml", "**/*.yaml", "sub", "ok.toml"}}, {name: "b", patterns: []string{"none/*.yml"}}})), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := runIn(t, sh, dir, append(env, "PATH="+path), builtScript)
		return r.Out(), err
	}
	path := stub + string(os.PathListSeparator) + os.Getenv("PATH")
	names := []string{"--no-fail.json", "-.json", "[id]/page.json", "i/page.json", "x y.yml", "x.yml", "y.yml", "é.yaml", "*.yml"}
	// A file no policy names is not handed over.
	out, err := run(t, path, nil, append(slices.Clone(names), "tsconfig.txt")...)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := strings.Split(strings.TrimSpace(strings.ReplaceAll(out, "\r", "")), "\n")
	said := "conftest: no file git tracks is one of the policy b"
	if !slices.Contains(got, said) {
		t.Errorf("a policy with no file is not said: %q", got)
	}
	got = slices.DeleteFunc(got, func(l string) bool { return l == said })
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
		"no file":                {path, nil, []string{"a.txt"}, "names no file"},
		"a line's end in a name": {path, nil, []string{"ok.yml", "a\nb.yml"}, "quotes a file name"},
		"a quote in a name":      {path, nil, []string{"ok.yml", `a"b.yml`}, "quotes a file name"},
		"a folder on the list":   {path, []string{"sub"}, []string{"ok.yml", "sub"}, "is a folder"},
		"another ending":         {path, nil, []string{"ok.yml", "ok.toml"}, "not JSON or YAML"},
		"no git":                 {stub, nil, []string{"ok.yml"}, "git"},
	} {
		out, err := run(t, c.path, c.folders, c.names...)
		if err == nil || !strings.Contains(out, c.why) || strings.Contains(out, "<./") {
			t.Errorf("%s: %v, %q, want %q and no run", name, err, out, c.why)
		}
	}
}
