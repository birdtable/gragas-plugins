package pnpmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestWhatESLintSilencesIsListedAndItsReportCounted: each file switches no-var off in one form. Every `var` the locked
// ESLint then says nothing of lies inside a comment the plugin lists, and the plugin counts the report ESLint wrote.
func TestWhatESLintSilencesIsListedAndItsReportCounted(t *testing.T) {
	const v = "var a = 1;"
	forms := []string{
		"/* eslint-disable */\n" + v + "\n",
		"/* eslint-disable no-var, 'eqeqeq' -- old */\n" + v + "\n",
		"/* eslint-disable no-var, eqeqeq */\n/* eslint-enable eqeqeq */\n" + v + "\n",
		"/* eslint-disable */\n/* eslint-enable no-var */\n" + v + "\n",
		v + " // eslint-disable-line no-var\n" + v + "\n",
		v + " /* eslint-disable-line */\n",
		v + " /* eslint-disable-line\n*/\n",
		"// eslint-disable-next-line\n" + v + "\n" + v + "\n",
		"/* eslint-disable-next-line\n no-var */\n" + v + "\n" + v + "\n",
		"// eslint-disable\n" + v + "\n",
		v + "\n/* eslint no-var: off, \"curly\": [2, \"multi\"] */\n" + v + "\n",
		"/* eslint no-var:0 curly:2 */\n" + v + "\n",
		"var b;\r/* eslint-disable-next-line */\u2028" + v + "\r" + v,
		"/*\ufeffeslint-disable\ufeff*/\n" + v + "\n",
		"const s = \"/* eslint-enable */\";\n/* eslint-disable */\n" + v + "\n",
	}
	project, home, program := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(project, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".npmrc", "package.json", "pnpm-lock.yaml"} {
		b, err := os.ReadFile(filepath.Join("fixture", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, b)
	}
	write("eslint.config.js", []byte("export default [{ rules: { \"no-var\": \"error\" } }];\n"))
	var files []wire.File
	lint := []string{"exec", "eslint", "--format", "json", "--output-file", "report.json"}
	for i, src := range forms {
		name := "f" + strconv.Itoa(i) + ".js"
		write(name, []byte(src))
		files = append(files, wire.File{Path: name, Data: wire.Bytes{Data: []byte(src)}})
		lint = append(lint, name)
	}
	if code, out := pnpm(t, project, home, "install", "--frozen-lockfile"); code != 0 {
		t.Fatalf("pnpm install --frozen-lockfile exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, lint...); code > 1 {
		t.Fatalf("eslint exited %d:\n%s", code, out)
	}
	report, err := os.ReadFile(filepath.Join(project, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var results []struct {
		FilePath string
		Messages []struct {
			RuleID string
			Line   int
		}
	}
	if err := json.Unmarshal(report, &results); err != nil || len(results) != len(forms) {
		t.Fatalf("%d results (%v):\n%s", len(results), err, report)
	}
	var listed wire.CommentsResponse
	call(t, program, "comments", wire.CommentsRequest{ToolVersion: "10.16.0", Files: files}, &listed)
	said := map[string]int{}
	for _, r := range results {
		name := filepath.Base(r.FilePath)
		var reported []int
		for _, m := range r.Messages {
			if m.RuleID == "no-var" {
				reported = append(reported, m.Line)
				said[name]++
			}
		}
		at, _ := strconv.Atoi(strings.TrimSuffix(name[1:], ".js"))
		for i, line := range strings.Split(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n").Replace(forms[at]), "\n") {
			if !strings.Contains(line, v) || slices.Contains(reported, i+1) {
				continue
			}
			// a rule's setting holds above itself too, and its row begins at its own line
			covers := func(c wire.Comment) bool {
				return c.Path == name && i+1 <= c.EndLine && (c.Line <= i+1 || strings.HasPrefix(c.Text, "/* eslint "))
			}
			if !slices.ContainsFunc(listed.Comments, covers) {
				t.Errorf("%q: ESLint says nothing of line %d, and no comment listed covers it: %+v", forms[at], i+1, listed.Comments)
			}
		}
	}
	root, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	var counted wire.ReportResponse
	call(t, program, "report", wire.ReportRequest{ToolVersion: "10.16.0", Root: filepath.ToSlash(root), Report: wire.File{Path: "report.json", Data: wire.Bytes{Data: report}},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
			PresetEntry: wire.PresetEntry{Key: "no-var", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}},
			Files:       []string{}, Exempt: []string{},
		}}}}}, &counted)
	got := map[string]int{}
	for _, c := range counted.Counts {
		got[c.Path] += c.Count
	}
	if len(got) == 0 || len(got) != len(said) {
		t.Errorf("counted %v, ESLint said %v", got, said)
	}
	for name, n := range said {
		if got[name] != n {
			t.Errorf("%s: counted %d, ESLint said %d", name, got[name], n)
		}
	}
}
