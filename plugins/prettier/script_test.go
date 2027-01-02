package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// fake stands where Prettier stands: it says what it was started with and from where, and ends as it is told.
const fake = `console.log(JSON.stringify([process.argv.slice(2), Object.keys(process.env).filter((k) => /^PRETTIER_(PERF|EXPERIMENTAL)/.test(k)), [process.cwd()]]))
if (process.env.FAKE_SIGNAL) process.kill(process.pid, process.env.FAKE_SIGNAL)
process.exit(Number(process.env.FAKE_EXIT ?? 0))
`

// project is a folder holding the placed script, the preset and what more is named.
func project(t *testing.T, more map[string]string) string {
	t.Helper()
	root := testkit.TempDir(t)
	files := map[string]string{"package.json": "{}", scriptAt: script, presetAt: "{}"}
	maps.Copy(files, more)
	for name, text := range files {
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestScript runs the placed script with node over a stand-in: the run line holds none of these words.
func TestScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	run := func(root string, words ...string) testkit.Result {
		return testkit.Program(node).Dir(root).
			Env("PRETTIER_PERF_REPEAT=1", "PRETTIER_EXPERIMENTAL_CLI=1", "FAKE_EXIT=1").
			Run(append([]string{scriptAt}, words...)...)
	}
	root := project(t, map[string]string{
		"node_modules/prettier/package.json": `{"name":"prettier"}`, "node_modules/prettier/bin/prettier.cjs": fake,
	})

	r := run(root, "--config", presetAt)
	var got [3][]string
	if err := json.Unmarshal([]byte(r.Stdout), &got); err != nil || len(got[2]) != 1 {
		t.Fatalf("exit %d, %q: %v", r.Code, r.Out(), err)
	}
	// Node names the folder with its links resolved, which the test's own name of it need not be.
	at := got[2][0]
	want := []string{"--check", "--config", filepath.Join(at, filepath.FromSlash(presetAt)),
		"--ignore-path", filepath.Join(at, ".gitignore"), ".", "!.gragas"}
	if !slices.Equal(got[0], want) {
		t.Errorf("Prettier got %q, want %q", got[0], want)
	}
	if len(got[1]) != 0 {
		t.Errorf("Prettier got the variables %q", got[1])
	}
	if r.Code != 1 {
		t.Errorf("exit %d, want Prettier's 1", r.Code)
	}

	// A Prettier that was killed judged nothing, and its run never ends as a pass.
	if killed := testkit.Program(node).Dir(root).Env("FAKE_SIGNAL=SIGKILL").Run(scriptAt, "--config", presetAt); killed.Code == 0 {
		t.Errorf("a killed Prettier passes: %q", killed.Out())
	}

	for _, words := range [][]string{{}, {"--write", presetAt}, {"--config", presetAt, "--write"}, {"--config", "prettier.json"}} {
		if r := run(root, words...); r.Code != 2 || !strings.Contains(r.Out(), "the words are") {
			t.Errorf("%q: exit %d, %q", words, r.Code, r.Out())
		}
	}
	if r := run(project(t, nil), "--config", presetAt); r.Code != 2 || !strings.Contains(r.Out(), "not installed") {
		t.Errorf("without Prettier: exit %d, %q", r.Code, r.Out())
	}
}

// TestScriptHeld: the placed script is taken as build writes it, and refused by name changed or with no bytes.
func TestScriptHeld(t *testing.T) {
	for _, at := range []string{scriptName, scriptAt} {
		if got, err := readConfig(conf(at, script)); err != nil || got != "" {
			t.Errorf("%s as written: %q %v", at, got, err)
		}
		changed := conf(at, script+"process.exit(0)\n")
		for _, c := range [][]byte{changed[0].Data.Data, nil} {
			bad := conf(at, string(c))
			if c == nil {
				bad[0].Data = nil
			}
			if _, err := readConfig(bad); err == nil || !strings.Contains(err.Error(), at) {
				t.Errorf("%s changed or with no bytes: %v", at, err)
			}
		}
	}
	if _, err := readConfig(conf("sub/"+scriptName, script)); err == nil {
		t.Error("a run.mjs below the root is not refused")
	}
}
