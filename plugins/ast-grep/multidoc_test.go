package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
)

// repoRoot is the folder that holds go.work, found upward from the test's folder.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.work above the test's folder")
		}
		dir = parent
	}
}

// pinnedAstGrep is the real ast-grep tools.yaml pins, placed in .tools/bin by `hatch tools fetch ast-grep`. It is no skip
// when it is missing: a test that skips proves nothing, so the run is red and names the fetch.
func pinnedAstGrep(t *testing.T) string {
	t.Helper()
	name := "ast-grep"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(repoRoot(t), ".tools", "bin", name)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the pinned ast-grep is not at %s (place it with: task go-tests, or hatch tools fetch -C . --platform %s/%s ast-grep): %v", path, runtime.GOOS, runtime.GOARCH, err)
	}
	return path
}

// twoRules is one rule file of two YAML documents, each a rule with a hit planted for it in multidocSource below.
const twoRules = `id: no-console-log
language: JavaScript
severity: warning
message: console.log is left in
rule:
  pattern: console.log($A)
---
id: no-eval
language: JavaScript
severity: warning
message: eval is called
rule:
  pattern: eval($A)
`

const multidocSource = `console.log(1);
eval("2");
`

// TestScanReadsEveryDocumentOfARuleFile runs the real, pinned ast-grep: `ast-grep scan --rule <file>` over a rule
// file of two documents, each with a planted hit, and both rules must be reported. The multi-document placement of a
// preset rests on this, so it is held against the tool and not against a recording.
func TestScanReadsEveryDocumentOfARuleFile(t *testing.T) {
	bin := pinnedAstGrep(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rules.yml"), []byte(twoRules), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "a.js"), []byte(multidocSource), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "scan", "--rule", "rules.yml", "--json=compact", "src")
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("ast-grep did not run: %v", err)
		}
		// Exit 1 is a run that found an error-severity match; both rules here are warnings, so any exit code is a fault.
		t.Fatalf("ast-grep scan exited %d: %s", ee.ExitCode(), errb.String())
	}
	var matches []struct {
		RuleID string `json:"ruleId"`
		File   string `json:"file"`
	}
	if err := json.Unmarshal(out.Bytes(), &matches); err != nil {
		t.Fatalf("the report is not one JSON list: %v\n%s", err, out.String())
	}
	var ids []string
	for _, m := range matches {
		ids = append(ids, m.RuleID)
	}
	sort.Strings(ids)
	want := []string{"no-console-log", "no-eval"}
	if len(ids) != len(want) || ids[0] != want[0] || ids[1] != want[1] {
		t.Fatalf("scan reported rules %v, want each rule of both documents once: %v\nstderr: %s", ids, want, errb.String())
	}
}
