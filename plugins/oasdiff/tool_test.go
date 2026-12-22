package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// realTool is the oasdiff that gate/ci-prepare.sh places from tools.yaml's row, seen from this package's folder, and
// realToolVersion what that release prints of itself.
const (
	realTool        = "../../.tools/bin/oasdiff"
	realToolVersion = "oasdiff version 1.45.0"
)

// TestRulesAreTheTools holds testdata/rules.txt to the list the pinned oasdiff prints of its own rules, id and level,
// both ways. Risk: a list that was taken wrongly, which the test that holds rules.go to it passes. It runs the tool in
// CI alone: outside it the test says it did not run, and in CI a missing tool is red.
func TestRulesAreTheTools(t *testing.T) {
	if os.Getenv("CI") != "true" {
		t.Skip("did not run: oasdiff is run in CI alone, so rules.txt was not held to it")
	}
	tool, err := exec.LookPath(realTool)
	if err != nil {
		t.Fatalf("CI has no %s, so rules.txt was not held to the tool: %v", realTool, err)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	run := func(args ...string) []byte {
		cmd := exec.CommandContext(t.Context(), tool, args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("oasdiff %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return out
	}
	if v := strings.TrimSpace(string(run("--version"))); v != realToolVersion {
		t.Fatalf("%s is not the pinned release: %q", realTool, v)
	}
	var checks []struct{ ID, Level string }
	if err := json.Unmarshal(run("checks", "changelog", "--format", "json"), &checks); err != nil {
		t.Fatalf("the tool's list is not the JSON this test reads: %v", err)
	}
	var got []string
	for _, c := range checks {
		got = append(got, c.ID+" "+c.Level)
	}
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "rules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for line := range strings.Lines(string(b)) {
		if !strings.HasPrefix(line, "#") {
			want = append(want, strings.TrimRight(line, "\r\n"))
		}
	}
	for _, row := range got {
		if !slices.Contains(want, row) {
			t.Errorf("the tool lists %q, and rules.txt does not", row)
		}
	}
	for _, row := range want {
		if !slices.Contains(got, row) {
			t.Errorf("rules.txt lists %q, and the tool does not", row)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the tool lists %d rules, rules.txt %d", len(got), len(want))
	}
	t.Logf("held %d rules of the tool to %d of rules.txt", len(got), len(want))
}
