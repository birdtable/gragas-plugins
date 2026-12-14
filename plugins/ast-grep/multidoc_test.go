package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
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

// presetRulesYAML is the preset as the plugin writes it: one YAML document to a rule, and a project's rule file of one
// rule that has the id of the second, whose values win over it.
const presetRulesYAML = "# gragas:preset\nid: no-console-log\nlanguage: JavaScript\nseverity: warning\nmessage: console.log is left in\nrule:\n  pattern: console.log($A)\n---\nid: no-eval\nlanguage: JavaScript\nseverity: warning\nmessage: eval is called\nrule:\n  pattern: eval($A)\n"

const projectRulesJSON = `{"rules":[{"id":"no-eval","language":"JavaScript","severity":"error","message":"eval is forbidden here","rule":{"pattern":"eval($A)"}},{"id":"no-debugger","language":"JavaScript","severity":"hint","message":"debugger is left in","rule":{"pattern":"debugger"}}]}`

const multidocSource = "console.log(1);\neval(\"2\");\ndebugger;\n"

type match struct {
	RuleID   string `json:"ruleId"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// scan runs the real, pinned ast-grep in dir with args and reads its report, a JSON list; an exit of 1 is a run that
// found an error-severity match, which the merged rules have.
func scan(t *testing.T, dir string, args ...string) map[string]match {
	t.Helper()
	cmd := exec.Command(pinnedAstGrep(t), append([]string{"scan", "--json=compact"}, args...)...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 1 {
			t.Fatalf("ast-grep did not run: %v\n%s", err, errb.String())
		}
	}
	var ms []match
	if err := json.Unmarshal(out.Bytes(), &ms); err != nil {
		t.Fatalf("the report is not one JSON list: %v\n%s", err, out.String())
	}
	got := map[string]match{}
	for _, m := range ms {
		got[m.RuleID] = m
	}
	return got
}

// TestRenderedRulesAreReadByThePinnedTool runs ast-grep 0.51.0 on the file the merge renders, a preset of YAML
// documents merged with a project's JSON rules: the file is one JSON object to a document, opened by ---. The tool reads
// it through --rule and through the ruleDirs of an sgconfig.yml of JSON, every rule fires, and the project's rule with the id
// of a preset rule is the one that is run. The tool's own report is the proof, not a recording.
func TestRenderedRulesAreReadByThePinnedTool(t *testing.T) {
	merged, err := merger{}.Merge(wire.MergeRequest{
		Preset:  []wire.File{{Path: "rules.yml", Data: wire.Bytes{Data: []byte(presetRulesYAML)}}},
		Project: []wire.File{{Path: "project.json", Data: wire.Bytes{Data: []byte(projectRulesJSON)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	rendered := merged.Files[0].Text
	if strings.Contains(rendered, "\nrule:\n") || !strings.Contains(rendered, "\n---\n{") {
		t.Fatalf("the rendered file is not one JSON object to a document:\n%s", rendered)
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("rules.yml", rendered)
	write("rules/rules.yml", rendered)
	write("src/a.js", multidocSource)
	write("sgconfig.yml", `{"ruleDirs":["rules"]}`+"\n")
	for name, got := range map[string]map[string]match{
		"--rule":   scan(t, dir, "--rule", "rules.yml", "src"),
		"ruleDirs": scan(t, dir, "src"),
	} {
		if len(got) != 3 {
			t.Fatalf("%s: reported %v, want the three rules once each", name, got)
		}
		if m := got["no-eval"]; m.Severity != "error" || m.Message != "eval is forbidden here" {
			t.Errorf("%s: no-eval is %+v, want the project's rule", name, m)
		}
		if m := got["no-console-log"]; m.Severity != "warning" {
			t.Errorf("%s: no-console-log is %+v, want the preset's rule", name, m)
		}
	}
}
