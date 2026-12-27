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

// pinnedAstGrep is the real ast-grep tools.yaml pins, placed in .tools/bin by `hatch tools fetch ast-grep`. Without it a
// test skips, but on CI, where a skip would be a quiet green, it fails.
func pinnedAstGrep(t *testing.T) string {
	t.Helper()
	name := "ast-grep"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(repoRoot(t), ".tools", "bin", name)
	if _, err := os.Stat(path); err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s (place it with: task go-tests, or hatch tools fetch -C . --platform %s/%s ast-grep): %v", path, runtime.GOOS, runtime.GOARCH, err)
		}
		t.Skipf("did not run: no %s (place it with: task go-tests, or hatch tools fetch -C . --platform %s/%s ast-grep)", path, runtime.GOOS, runtime.GOARCH)
	}
	return path
}

// projectRulesJSON is a rule file of the project's own, with one rule.
const projectRulesJSON = `{"id":"no-debugger","language":"JavaScript","severity":"hint","message":"debugger is left in","rule":{"pattern":"debugger"}}` + "\n"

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

// TestRenderedRulesAreReadByThePinnedTool runs ast-grep 0.51.0 on the file build writes, beside a rule of the
// project's own in a folder of its own. The tool reads the built file through --rule and both folders through the
// ruleDirs of an sgconfig.yml of JSON, and every rule fires. The tool's own report is the proof, not a recording.
func TestRenderedRulesAreReadByThePinnedTool(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, pattern, message string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityWarning, Rules: []string{key},
			Value: wire.Value(`{"pattern":"` + pattern + `"}`), Options: wire.Value(`{"language":"JavaScript","message":"` + message + `"}`)}}
	}
	built, err := p.Build(wire.BuildRequest{ToolVersion: "0.51.0", Mark: "gragas:preset", Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{
		entry("no-console-log", "console.log($A)", "console.log is left in"), entry("no-eval", "eval($A)", "eval is called"),
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	rendered := built.Files[0].Text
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
	write("own/rules.yml", projectRulesJSON)
	write("src/a.js", multidocSource)
	write("sgconfig.yml", `{"ruleDirs":["rules","own"]}`+"\n")
	if got := scan(t, dir, "--rule", "rules.yml", "src"); len(got) != 2 {
		t.Fatalf("--rule: reported %v, want the two built rules once each", got)
	}
	for name, got := range map[string]map[string]match{
		"ruleDirs": scan(t, dir, "src"),
	} {
		if len(got) != 3 {
			t.Fatalf("%s: reported %v, want the three rules once each", name, got)
		}
		if m := got["no-eval"]; m.Severity != "warning" || m.Message != "eval is called" {
			t.Errorf("%s: no-eval is %+v, want the preset's rule", name, m)
		}
		if m := got["no-console-log"]; m.Severity != "warning" {
			t.Errorf("%s: no-console-log is %+v, want the preset's rule", name, m)
		}
	}
}
