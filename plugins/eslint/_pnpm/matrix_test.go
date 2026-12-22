package pnpmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEveryRuleOfThePresetRuns: ESLint lints a file of each type the preset names with each rule of the preset of
// testdata/bindings, and none dies; a plain JavaScript file has no finding of a typescript-eslint rule, and a
// TypeScript one still does. The packages are those of matrix/package-lock.json, at the versions of installs.yaml.
func TestEveryRuleOfThePresetRuns(t *testing.T) {
	answer, err := os.ReadFile(filepath.Join("..", "3.2.0", "testdata", "bindings", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer, &resp); err != nil || len(resp.Ok.Files) != 1 {
		t.Fatalf("the bindings' response is not one preset file: %v", err)
	}
	project, home := t.TempDir(), t.TempDir()
	if err := os.CopyFS(project, os.DirFS("matrix")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "gragas.eslint.config.js"), []byte(resp.Ok.Files[0].Text), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) []byte {
		cmd := exec.Command(name, args...)
		cmd.Dir = project
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "NODE_AUTH_TOKEN=", "npm_config_cache="+filepath.Join(home, "cache"))
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s%s", name, strings.Join(args, " "), err, out, stderr.String())
		}
		return out
	}
	// --legacy-peer-deps: the waiver the preset's own note names, for eslint-plugin-react.
	run("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")
	var got struct {
		Rules    int
		Dies     []string
		Findings map[string][]string
	}
	if out := run("node", "matrix.mjs"); json.Unmarshal(out, &got) != nil {
		t.Fatalf("matrix.mjs printed no result:\n%s", out)
	}
	if got.Rules < 160 || len(got.Findings) != 5 {
		t.Fatalf("matrix.mjs ran %d rules and %d clean files", got.Rules, len(got.Findings))
	}
	if len(got.Dies) > 0 {
		t.Errorf("rules that die:\n%s", strings.Join(got.Dies, "\n"))
	}
	for file, rules := range got.Findings {
		ts := 0
		for _, r := range rules {
			if strings.HasPrefix(r, "fatal: ") {
				t.Errorf("%s: %s", file, r)
			}
			if strings.HasPrefix(r, "@typescript-eslint/") {
				ts++
				if file != "clean.ts" {
					t.Errorf("%s, a clean JavaScript file, has a finding of %s", file, r)
				}
			}
		}
		if file == "clean.ts" && ts == 0 {
			t.Errorf("clean.ts, which has no types, has no finding of a typescript-eslint rule: %v", rules)
		}
	}
}
