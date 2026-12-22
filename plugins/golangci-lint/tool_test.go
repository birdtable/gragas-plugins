package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// realTool is the golangci-lint that gate/ci-prepare.sh and the Taskfile place from tools.yaml's row, seen from
// this package's folder, and realToolVersion what that release prints of itself.
const (
	realTool        = "../../.tools/bin/golangci-lint"
	realToolVersion = "golangci-lint has version 2.15.0 "
)

// readByTool is what the real tool says of one config: golangci-lint linters --json -c <file>, red on a file
// it refuses.
func readByTool(t *testing.T, tool, config string) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, "golangci.json")
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), tool, "linters", "--json", "-c", file)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// TestTheToolReadsEveryRecordedPreset gives the pinned golangci-lint every preset the cases record. Risk: a preset
// the tool refuses, which every test that only compares text passes. Outside CI the test says it did not run when
// the tool is not there; in CI a missing tool is red. Planted failures: a config naming no real
// linter, and severity rules with no default severity, are refused.
func TestTheToolReadsEveryRecordedPreset(t *testing.T) {
	tool, err := exec.LookPath(realTool)
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s, so no preset was held to the tool: %v", realTool, err)
		}
		t.Skipf("did not run: no %s, so no preset was held to the tool", realTool)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), tool, "version").CombinedOutput(); err != nil || !strings.HasPrefix(string(out), realToolVersion) {
		t.Fatalf("%s is not the pinned release (%v): %s", realTool, err, out)
	}
	if out, err := readByTool(t, tool, `{"version":"2","linters":{"enable":["nosuchlinter"]}}`); err == nil {
		t.Fatalf("the tool accepts a linter that does not exist, so it holds nothing: %s", out)
	}
	// The fault that got through: severity rules and no default severity.
	if out, err := readByTool(t, tool, `{"version":"2","linters":{"enable":["gocritic"]},"severity":{"rules":[{"linters":["gocritic"],"severity":"warning"}]}}`); err == nil || !strings.Contains(string(out), "no default severity defined") {
		t.Fatalf("the tool does not refuse severity rules with no default severity (%v): %s", err, out)
	}
	answers, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*-preset", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	held := 0
	for _, answer := range answers {
		b, err := os.ReadFile(answer)
		if err != nil {
			t.Fatal(err)
		}
		var resp struct {
			Ok *struct {
				Files []struct{ Text string }
			}
		}
		if err := json.Unmarshal(b, &resp); err != nil {
			t.Fatalf("%s: %v", answer, err)
		}
		// A case that records a refusal holds no preset.
		if resp.Ok == nil {
			continue
		}
		for _, f := range resp.Ok.Files {
			held++
			if out, err := readByTool(t, tool, f.Text); err != nil {
				t.Errorf("%s: the tool refuses the preset: %v\n%s", answer, err, out)
			}
		}
	}
	if held == 0 {
		t.Fatalf("no recorded preset under %s, so the tool held nothing", bundle)
	}
}
