// Package wasm builds a plugin's committed module on a hosted runner, for golden-update.yml.
package wasm

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write one plugin's plugin.wasm and its digest (gate/wasm-update.sh)")

var root = filepath.Join("..", "..")

// matched is the folders a -run pattern's second part names; a pattern with no second part names them all.
func matched(run string, folders []string) ([]string, error) {
	_, sub, _ := strings.Cut(run, "/")
	pattern, err := regexp.Compile(sub)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range folders {
		if pattern.MatchString(f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// TestAWidePatternNamesMoreThanOnePlugin: only a pattern that names one folder gets a build.
func TestAWidePatternNamesMoreThanOnePlugin(t *testing.T) {
	t.Parallel()
	for run, want := range map[string]int{
		"^TestTheModuleIsBuilt$/^tsc$": 1, "^TestTheModuleIsBuilt$": 2, "TestTheModuleIsBuilt/s": 2, "TestTheModuleIsBuilt/^no$": 0,
	} {
		if got, err := matched(run, []string{"eslint", "tsc"}); err != nil || len(got) != want {
			t.Errorf("%s names %v (%v), want %d", run, got, err, want)
		}
	}
}

// holdsEveryPlugin: each folder under plugins/ has a name the script takes, a -run pattern can name it alone, and the
// script, on a copy and with the hosted runner's variables taken out, refuses it and writes nothing.
func holdsEveryPlugin(t *testing.T, folders []string) {
	t.Helper()
	script, err := os.ReadFile(filepath.Join(root, "gate", "wasm-update.sh"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	copied := filepath.Join(dir, "gate", "wasm-update.sh")
	if err := os.Mkdir(filepath.Dir(copied), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, script, 0o600); err != nil {
		t.Fatal(err)
	}
	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GITHUB_ACTIONS=") || strings.HasPrefix(v, "RUNNER_ENVIRONMENT=")
	})
	for _, name := range folders {
		named, err := matched("^TestTheModuleIsBuilt$/^"+name+"$", folders)
		if !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(name) || err != nil || len(named) != 1 {
			t.Errorf("plugins/%s: not a name the script takes and a pattern names alone (%v, %v)", name, named, err)
		}
		cmd := exec.Command("sh", "gate/wasm-update.sh", name)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		if err == nil || string(out) != "gate/wasm-update.sh runs on a GitHub-hosted runner of GitHub Actions alone\n" {
			t.Errorf("plugins/%s: got %v and %q, want the refusal of a machine that is not hosted", name, err, out)
		}
	}
	if left, err := filepath.Glob(filepath.Join(dir, "*", "*")); err != nil || len(left) != 1 {
		t.Errorf("a refused run wrote into its tree: %v (%v)", left, err)
	}
}

// TestTheModuleIsBuilt holds every plugin folder to what a build of it takes, without -update. Under -update it has
// one subtest, for the plugin the pattern names, and writes that plugin's module. A run whose pattern names more than one plugin, or none, is refused before anything is built.
func TestTheModuleIsBuilt(t *testing.T) {
	entries, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	var folders []string
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, e.Name())
		}
	}
	if !*update {
		holdsEveryPlugin(t, folders)
		return
	}
	named, err := matched(flag.Lookup("test.run").Value.String(), folders)
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 1 {
		t.Fatalf("the pattern names %d plugins, and one is built in a run: ^TestTheModuleIsBuilt$/^<plugin>$", len(named))
	}
	t.Run(named[0], func(t *testing.T) {
		out, err := exec.Command("sh", filepath.Join(root, "gate", "wasm-update.sh"), named[0]).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Logf("%s", out)
	})
}
