package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestTheToolReadsHTMLForEachLanguageOfInHTML holds inHTML to the pinned ast-grep: a rule of each of its languages
// matches in an HTML file, and a file of a language no rule names is passed over without a word, which is why the plan
// refuses one.
func TestTheToolReadsHTMLForEachLanguageOfInHTML(t *testing.T) {
	tool := pinnedAstGrep(t)
	dir := t.TempDir()
	record := filepath.Join(bundle, "testdata", "record")
	// The rules lie in the folder of their record call, the files they read beside every call's.
	at := func(f string) string {
		if f == "rules.yml" {
			return filepath.Join("16-findings", f)
		}
		return f
	}
	for _, f := range []string{"rules.yml", "css.html", "javascript.html", "typescript.html", "tsx.html"} {
		b, err := os.ReadFile(filepath.Join(record, at(f)))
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
	// A rule of severity warning exits 0, so another exit is the tool's own.
	r := tool.Dir(dir).Env("PWD="+dir).Run("scan", "--rule", "rules.yml", "--json=compact",
		"css.html", "javascript.html", "typescript.html", "tsx.html", "other.py")
	if r.Code != 0 {
		t.Fatalf("scan, exit %d:\n%s", r.Code, r.Out())
	}
	var matches []struct {
		File   string `json:"file"`
		RuleID string `json:"ruleId"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &matches); err != nil {
		t.Fatalf("%v\n%s", err, r.Stdout)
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
