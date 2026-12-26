package wasm

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// run copies the script and what it reads into a tree of its own, with the given bundle folders of one plugin,
// and runs it there as the given kind of runner.
func run(t *testing.T, runner, releases string, versions ...string) (dir, out string, err error) {
	t.Helper()
	dir = t.TempDir()
	write := func(rel, content string) {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"wasm-update.sh", "build-wasm.sh", "read-pins.sh", "pins.conf"} {
		b, err := os.ReadFile(filepath.Join(root, "gate", f))
		if err != nil {
			t.Fatal(err)
		}
		write("gate/"+f, string(b))
	}
	write("RELEASES", releases)
	write("plugins/demo/go.mod", "module demo\n\ngo 1.27.5\n")
	write("plugins/demo/main.go", "package main\n\nfunc main() {}\n")
	for _, v := range versions {
		write("plugins/demo/"+v+"/plugin.json", stale)
	}
	cmd := exec.Command("sh", "gate/wasm-update.sh", "demo")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GITHUB_ACTIONS=true", "RUNNER_ENVIRONMENT="+runner)
	b, err := cmd.CombinedOutput()
	return dir, string(b), err
}

const stale = "{\n  \"wasm\": \"sha256:00\"\n}\n"

// TestTheScriptRefuses: each row is a tree or a machine the script writes nothing on.
func TestTheScriptRefuses(t *testing.T) {
	t.Parallel()
	for name, row := range map[string]struct {
		runner, releases string
		versions         []string
		want             string
	}{
		"no folder":             {"github-hosted", "", nil, "holds 0 bundle folders"},
		"two folders":           {"github-hosted", "", []string{"1.0.0", "2.0.0"}, "holds 2 bundle folders that RELEASES does not record, and one is written: plugins/demo/1.0.0 plugins/demo/2.0.0"},
		"a released folder":     {"github-hosted", "demo/v1.0.0 abc\n", []string{"1.0.0"}, "holds 0 bundle folders"},
		"a self-hosted machine": {"self-hosted", "", []string{"1.0.0"}, "GitHub-hosted runner"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, out, err := run(t, row.runner, row.releases, row.versions...)
			if err == nil || !strings.Contains(out, row.want) {
				t.Errorf("got %v and %q, want a refusal holding %q", err, out, row.want)
			}
			if m, _ := filepath.Glob(filepath.Join(dir, "plugins", "demo", "*", "plugin.wasm")); len(m) != 0 {
				t.Errorf("a refused run wrote %v", m)
			}
		})
	}
}

// TestTheScriptWritesTheUnreleasedFolderAlone: the released folder beside it keeps its bytes and gains no module.
func TestTheScriptWritesTheUnreleasedFolderAlone(t *testing.T) {
	t.Parallel()
	dir, out, err := run(t, "github-hosted", "demo/v1.0.0 abc\n", "1.0.0", "2.0.0")
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	read := func(rel string) string {
		b, _ := os.ReadFile(filepath.Join(dir, "plugins", "demo", filepath.FromSlash(rel)))
		return string(b)
	}
	if read("1.0.0/plugin.json") != stale || read("1.0.0/plugin.wasm") != "" {
		t.Error("the released folder was written")
	}
	if read("2.0.0/plugin.wasm") == "" || !strings.Contains(out, "sha256:") || read("2.0.0/plugin.json") == stale {
		t.Errorf("the unreleased folder was not written: %s", out)
	}
}
