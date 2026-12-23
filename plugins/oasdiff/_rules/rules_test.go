// This test is the Taskfile's plugins-oasdiff-rules member, which CI runs: it needs the real oasdiff, which is placed
// for Linux alone, so go test ./... leaves this folder out (its name starts with an underscore).
package rules

import (
	"encoding/json"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const (
	realTool = "../../../.tools/bin/oasdiff"
	stored   = "../3.0.0/testdata/rules.txt"
)

// TestTheStoredRulesAreTheToolsOwn compares testdata/rules.txt, which rules.go is held to, with the list the pinned
// oasdiff prints of itself: every id and its level. Risk: a rule of the tool's that the preset does not name, so does not
// switch off, or one held at another level. A missing tool is red.
func TestTheStoredRulesAreTheToolsOwn(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), realTool, "checks", "changelog", "--format", "json").Output()
	if err != nil {
		t.Fatalf("%s: %v", realTool, err)
	}
	var printed []struct{ ID, Level string }
	if err := json.Unmarshal(out, &printed); err != nil {
		t.Fatalf("the list is no JSON array: %v", err)
	}
	var tool []string
	for _, c := range printed {
		tool = append(tool, c.ID+" "+c.Level)
	}
	slices.Sort(tool)

	b, err := os.ReadFile(stored)
	if err != nil {
		t.Fatal(err)
	}
	var held []string
	for line := range strings.Lines(string(b)) {
		if !strings.HasPrefix(line, "#") {
			held = append(held, strings.TrimRight(line, "\r\n"))
		}
	}
	slices.Sort(held)

	for _, r := range tool {
		if !slices.Contains(held, r) {
			t.Errorf("oasdiff has %q, which rules.txt does not", r)
		}
	}
	for _, r := range held {
		if !slices.Contains(tool, r) {
			t.Errorf("rules.txt has %q, which oasdiff does not", r)
		}
	}
	if !slices.Equal(tool, held) {
		t.Errorf("oasdiff lists %d rules and rules.txt %d", len(tool), len(held))
	}
}
