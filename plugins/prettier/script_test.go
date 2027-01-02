package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fake stands where Prettier stands: it says what it was started with, and ends as it is told.
const fake = `console.log(JSON.stringify([process.argv.slice(2), Object.keys(process.env).filter((k) => /^PRETTIER_(PERF|EXPERIMENTAL)/.test(k))]))
process.exit(Number(process.env.FAKE_EXIT ?? 0))
`

// TestScript runs the placed script with node over a stand-in: the run line holds none of these words.
func TestScript(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"package.json": "{}", "node_modules/prettier/package.json": `{"name":"prettier"}`,
		"node_modules/prettier/bin/prettier.cjs": fake, scriptAt: script, presetAt: "{}",
	} {
		at := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(words ...string) (string, int) {
		cmd := exec.Command("node", append([]string{scriptAt}, words...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PRETTIER_PERF_REPEAT=1", "PRETTIER_EXPERIMENTAL_CLI=1", "FAKE_EXIT=1")
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return string(out), cmd.ProcessState.ExitCode()
	}

	out, code := run("--config", presetAt)
	var got [2][]string
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("exit %d, %q: %v", code, out, err)
	}
	want := []string{"--check", "--config", filepath.Join(root, filepath.FromSlash(presetAt)),
		"--ignore-path", filepath.Join(root, ".gitignore"), ".", "!.gragas"}
	if !slices.Equal(got[0], want) {
		t.Errorf("Prettier got %q, want %q", got[0], want)
	}
	if len(got[1]) != 0 {
		t.Errorf("Prettier got the variables %q", got[1])
	}
	if code != 1 {
		t.Errorf("exit %d, want Prettier's 1", code)
	}

	for _, words := range [][]string{{}, {"--write", presetAt}, {"--config", presetAt, "--write"}, {"--config", "prettier.json"}} {
		if out, code := run(words...); code != 2 || !strings.Contains(out, "the words are") {
			t.Errorf("%q: exit %d, %q", words, code, out)
		}
	}
	if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	if out, code := run("--config", presetAt); code != 2 || !strings.Contains(out, "not installed") {
		t.Errorf("without Prettier: exit %d, %q", code, out)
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
