package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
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

// TestTheToolReadsEveryRecordedBuild gives the pinned ast-grep every rules.yml the cases record. Risk: a file the
// tool refuses, which every test that only compares text passes. Planted failures: a rule of a language the tool
// does not have, and a rule that matches by nothing, are refused.
func TestTheToolReadsEveryRecordedBuild(t *testing.T) {
	tool := pinnedAstGrep(t)
	for name, rules := range map[string]string{
		"an unknown language": "id: a\nlanguage: NoSuchLanguage\nrule:\n  pattern: a\n",
		"an empty rule":       "id: a\nlanguage: JavaScript\nrule: {}\n",
	} {
		if out, err := readByAstGrep(t, tool, rules); err == nil {
			t.Fatalf("the tool accepts %s, so it holds nothing: %s", name, out)
		}
	}
	answers, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*-build", "response.json"))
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
				Files []struct{ Text, Role string }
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
			if f.Role != string(wire.RoleBuilt) {
				continue
			}
			held++
			if out, err := readByAstGrep(t, tool, f.Text); err != nil {
				t.Errorf("%s: the tool refuses the built file: %v\n%s", answer, err, out)
			}
		}
	}
	if held == 0 {
		t.Fatalf("no recorded build under %s, so the tool held nothing", bundle)
	}
}

// TestAProjectReadsThePlacedFile: a made-up project whose sgconfig.yml names the placed folder in ruleDirs is red on
// a bad example. Risk: a built file the project's own config does not read. Planted failure: the same project without
// the line passes the bad example, so it is the line that makes the tool read the file.
func TestAProjectReadsThePlacedFile(t *testing.T) {
	tool := pinnedAstGrep(t)
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "12-build", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Text, Role string }
		}
	}
	if err := json.Unmarshal(b, &resp); err != nil {
		t.Fatal(err)
	}
	built := ""
	for _, f := range resp.Ok.Files {
		if f.Role == string(wire.RoleBuilt) {
			built = f.Text
		}
	}
	if built == "" {
		t.Fatal("case 12-build records no built file")
	}
	const line = "ruleDirs:\n  - .gragas/presets/ast-grep\n"
	for name, c := range map[string]struct {
		config, source string
		red            bool
	}{
		"a bad example":                  {line, "eval(input);\n", true},
		"a good example":                 {line, "JSON.parse(input);\n", false},
		"a bad example without the line": {"ruleDirs: []\n", "eval(input);\n", false},
	} {
		dir := t.TempDir()
		for path, text := range map[string]string{
			".gragas/presets/ast-grep/rules.yml": built,
			"sgconfig.yml":                       c.config,
			"src/app.js":                         c.source,
		} {
			full := filepath.Join(dir, filepath.FromSlash(path))
			if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		cmd := exec.CommandContext(t.Context(), tool, "scan")
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if red := err != nil; red != c.red || c.red && !strings.Contains(string(out), "no-eval") {
			t.Errorf("%s: ast-grep ended %v, want red %v:\n%s", name, err, c.red, out)
		}
	}
}
