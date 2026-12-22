package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// readByAstGrep is what the real tool says of one rule file, scanned over an empty folder, so it matches nothing and
// is red only on a file it refuses.
func readByAstGrep(t *testing.T, tool, rules string) ([]byte, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "src"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.yml"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), tool, "scan", "--rule", "rules.yml", "src")
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// TestTheToolReadsEveryRecordedPreset gives the pinned ast-grep every preset the cases record. Risk: a preset the
// tool refuses, which every test that only compares text passes. Planted failures: a rule of a language the tool
// does not have, and a rule that matches by nothing, are refused.
func TestTheToolReadsEveryRecordedPreset(t *testing.T) {
	tool := pinnedAstGrep(t)
	for name, rules := range map[string]string{
		"an unknown language": "id: a\nlanguage: NoSuchLanguage\nrule:\n  pattern: a\n",
		"an empty rule":       "id: a\nlanguage: JavaScript\nrule: {}\n",
	} {
		if out, err := readByAstGrep(t, tool, rules); err == nil {
			t.Fatalf("the tool accepts %s, so it holds nothing: %s", name, out)
		}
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
			if out, err := readByAstGrep(t, tool, f.Text); err != nil {
				t.Errorf("%s: the tool refuses the preset: %v\n%s", answer, err, out)
			}
		}
	}
	if held == 0 {
		t.Fatalf("no recorded preset under %s, so the tool held nothing", bundle)
	}
}
