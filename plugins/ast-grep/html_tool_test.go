package main

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// TestTheToolReadsHTMLForEachLanguageOfInHTML holds inHTML to the pinned ast-grep: a rule of each of its languages
// matches in an HTML file, and a file of a language no rule names is passed over without a word, which is why the plan
// refuses one. Planted: a rule whose element no page holds matches nothing.
func TestTheToolReadsHTMLForEachLanguageOfInHTML(t *testing.T) {
	tool := pinnedAstGrep(t)
	dir := t.TempDir()
	record := filepath.Join(bundle, "testdata", "record")
	for _, f := range []string{"rules.yml", "css.html", "javascript.html", "typescript.html", "tsx.html"} {
		b, err := os.ReadFile(filepath.Join(record, f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "other.py"), []byte("eval(\"1\")\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), tool, "scan", "--rule", "rules.yml", "--json=compact",
		"css.html", "javascript.html", "typescript.html", "tsx.html", "other.py")
	cmd.Dir = dir
	// A rule of severity warning exits 0, so an error is the tool's own.
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("scan: %v\n%s", err, out)
	}
	var matches []struct {
		File   string `json:"file"`
		RuleID string `json:"ruleId"`
	}
	if err := json.Unmarshal(out, &matches); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	got := map[string]bool{}
	for _, m := range matches {
		got[m.File+" "+m.RuleID] = true
	}
	want := []string{"css.html no-red", "javascript.html no-eval-js", "tsx.html no-eval-tsx", "typescript.html no-eval-ts"}
	if have := slices.Sorted(maps.Keys(got)); !slices.Equal(have, want) {
		t.Errorf("the tool matched %q, want %q", have, want)
	}
}
