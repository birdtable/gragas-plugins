package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// realTool is the golangci-lint that gate/ci-prepare.sh and the Taskfile place from tools.yaml's row, seen from
// this package's folder, and realToolVersion what that release prints of itself.
const (
	realTool        = "../../.tools/bin/golangci-lint"
	realToolVersion = "golangci-lint has version 2.15.0 "
)

// readByTool is what the real tool says of one config: golangci-lint linters --json -c <file>, red on a file
// it refuses. The file stands in a git repository of its own, as a project does: the built file counts its paths from the
// repository's root.
func readByTool(t *testing.T, tool *testkit.Binary, config string) testkit.Result {
	t.Helper()
	dir := t.TempDir()
	file := filepath.Join(dir, ".golangci.yml")
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return tool.Dir(dir).Env("PWD="+dir).Run("linters", "--json", "-c", file)
}

// TestTheToolReadsEveryRecordedPreset gives the pinned golangci-lint every preset the cases record. Risk: a preset
// the tool refuses, which every test that only compares text passes. Outside CI the test says it did not run when
// the tool is not there; in CI a missing tool is red. Planted failures: a config naming no real
// linter, and severity rules with no default severity, are refused.
func TestTheToolReadsEveryRecordedPreset(t *testing.T) {
	tool := pinnedTool(t)
	if r := tool.Run("version"); r.Code != 0 || !strings.HasPrefix(r.Out(), realToolVersion) {
		t.Fatalf("%s is not the pinned release (exit %d): %s", realTool, r.Code, r.Out())
	}
	if r := readByTool(t, tool, `{"version":"2","linters":{"enable":["nosuchlinter"]}}`); r.Code == 0 || !strings.Contains(r.Out(), "nosuchlinter") {
		t.Fatalf("the tool does not refuse a linter that does not exist, so it holds nothing (exit %d): %s", r.Code, r.Out())
	}
	// The fault that got through: severity rules and no default severity.
	if r := readByTool(t, tool, `{"version":"2","linters":{"enable":["gocritic"]},"severity":{"rules":[{"linters":["gocritic"],"severity":"warning"}]}}`); r.Code == 0 || !strings.Contains(r.Out(), "no default severity defined") {
		t.Fatalf("the tool does not refuse severity rules with no default severity (exit %d): %s", r.Code, r.Out())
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
			if r := readByTool(t, tool, f.Text); r.Code != 0 {
				t.Errorf("%s: the tool refuses the preset, exit %d:\n%s", answer, r.Code, r.Out())
			}
		}
	}
	if held == 0 {
		t.Fatalf("no recorded preset under %s, so the tool held nothing", bundle)
	}
}

// TestAWholeNumberReachesRevive runs the pinned golangci-lint over the laid file under the name the plugin gives it.
// Risk: revive's argument-limit takes a whole number alone, and golangci-lint reads every number of a file named .json
// as a float, so revive does not start. The number is the rulebook's in one case and project.yml's in the other. Each
// run has a cache of its own, since a cache filled under one reading answers for the other.
func TestAWholeNumberReachesRevive(t *testing.T) {
	tool := pinnedTool(t)
	const limit = `{"linters": {"settings": {"revive": {"rules": [{"name": "argument-limit", "arguments": [6]}]}}}}`
	for name, c := range map[string]struct{ settings, project string }{
		"in settings.yml": {settings: limit},
		"in project.yml":  {settings: `{}`, project: limit},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := presetWith(t, c.settings, "revive")
			if err != nil {
				t.Fatal(err)
			}
			laid, text := r.Files[0].Path, r.Files[0].Text
			if c.project != "" {
				placed, err := own(t, []byte(text), []byte(c.project))
				if err != nil {
					t.Fatal(err)
				}
				text = string(placed)
			}
			out, code := lint(t, tool, laid, text, "// Package p is a fixture.\npackage p\n\n"+
				"// Six takes six.\nfunc Six(a, b, c, d, e, f int) {}\n\n"+
				"// Seven takes seven.\nfunc Seven(a, b, c, d, e, f, g int) {}\n")
			if code != 1 || strings.Count(out, "max 6 but got") != 1 || !strings.Contains(out, "max 6 but got 7") {
				t.Errorf("want Seven found and not Six under %s, exit %d:\n%s", laid, code, out)
			}
		})
	}
}

// TestAWholeNumberReachesReviveThroughTheCopy runs the pinned golangci-lint over the copy a fixture run is given, under
// the copy's name, for the same risk: the copy is not the laid file.
func TestAWholeNumberReachesReviveThroughTheCopy(t *testing.T) {
	tool := pinnedTool(t)
	r, err := presetWith(t, `{"linters": {"settings": {"revive": {"rules": [{"name": "argument-limit", "arguments": [6]}]}}}}`, "revive")
	if err != nil {
		t.Fatal(err)
	}
	req := runRequest([]string{"pairs/a/bad.go"}, 0)
	root, err := document([]byte(r.Files[0].Text))
	if err != nil {
		t.Fatal(err)
	}
	built, err := rootPaths(root, builtPathMode)
	if err != nil {
		t.Fatal(err)
	}
	req.Config = []wire.Config{cfg(r.Files[0].Path, string(built))}
	plan, err := newTest(t).Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	placed := plan.Steps[len(plan.Steps)-1].Run.Place
	if len(placed) != 1 {
		t.Fatalf("the run places no copy: %v", placed)
	}
	out, code := lint(t, tool, placed[0].Path, string(placed[0].Data.Raw()), "// Package p is a fixture.\npackage p\n\n"+
		"// Seven takes seven.\nfunc Seven(a, b, c, d, e, f, g int) {}\n")
	if code != 1 || !strings.Contains(out, "max 6 but got 7") {
		t.Errorf("want Seven found under %s, exit %d:\n%s", placed[0].Path, code, out)
	}
}

// TestAMergeKeyLeavesGovetOn holds the key "<<" to the tool, which reads the laid file as YAML: there the key, written
// without quotes, would bring disable into linters.
func TestAMergeKeyLeavesGovetOn(t *testing.T) {
	tool := pinnedTool(t)
	r, err := presetWith(t, `{}`, "govet")
	if err != nil {
		t.Fatal(err)
	}
	laid := r.Files[0].Path
	placed, err := own(t, []byte(r.Files[0].Text), []byte(`{"linters": {"<<": {"disable": ["govet"]}}}`))
	if err != nil {
		t.Fatal(err)
	}
	out, code := lint(t, tool, laid, string(placed),
		"// Package p is a fixture.\npackage p\n\nimport \"fmt\"\n\n// Say says.\nfunc Say() { fmt.Printf(\"%d\\n\", \"a\") }\n")
	if code != 1 || !strings.Contains(out, "(govet)") {
		t.Errorf("want govet's finding, exit %d:\n%s", code, out)
	}
}

// pinnedTool is the real tool, run in the environment the test has: a test that needs it fails in CI without it. Dir
// sets no PWD, so a run in a folder gives it.
func pinnedTool(t *testing.T) *testkit.Binary {
	t.Helper()
	tool, err := exec.LookPath(realTool)
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s, so nothing was held to the tool: %v", realTool, err)
		}
		t.Skipf("did not run: no %s, so nothing was held to the tool", realTool)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	return testkit.Program(tool).Env(os.Environ()...)
}

// lint runs tool on one Go file with config laid at the name given, with a cache of its own.
func lint(t *testing.T, tool *testkit.Binary, laid, config, source string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	for file, data := range map[string]string{laid: config, "go.mod": "module example.test/p\n\ngo 1.22\n", "a.go": source} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return runIn(t, tool, dir, laid)
}

// runIn is golangci-lint run in dir, which holds the module and the config at the name given.
func runIn(t *testing.T, tool *testkit.Binary, dir, laid string) (string, int) {
	t.Helper()
	return runCached(t, tool, dir, laid, t.TempDir())
}

// runCached is runIn with the cache the caller names.
func runCached(t *testing.T, tool *testkit.Binary, dir, laid, cache string) (string, int) {
	t.Helper()
	env := []string{"GOLANGCI_LINT_CACHE=" + cache, "GOWORK=off"}
	// The tool and go get the variables they need by name. Beside these, go-testkit's clean environment lets through
	// the Go runtime's own knobs (GODEBUG, GORACE, GOTRACEBACK, GOCOVERDIR), what Windows needs to start a process
	// and testkit's own variables, and no more.
	for _, name := range []string{"PATH", "HOME", "GOROOT", "GOCACHE", "GOPATH", "SystemRoot", "TEMP", "LocalAppData"} {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	r := testkit.Program(tool.Path()).Dir(dir).Env(env...).Run("run", "-c", laid, "--show-stats=false")
	if r.Code < 0 {
		t.Fatal(r.Stderr)
	}
	return r.Out(), r.Code
}

// TestTheKeptCacheGivesNoReadingsAnswerToAnother runs the pinned golangci-lint twice over one module with one cache,
// as runs of one project have. Its key holds a linter's settings and not the file they came from, so a number read as a
// float in one run would answer for the whole number of the next. The configs as written are the control: the second
// run of them ends at 0 without the finding, or this test sees nothing. The configs as the plugin's plan loads them give
// it. Either way the second config over an empty cache gives it, so the cache is the only difference.
func TestTheKeptCacheGivesNoReadingsAnswerToAnother(t *testing.T) {
	tool := pinnedTool(t)
	limit := func(n string) string {
		return `{"version":"2","linters":{"default":"none","enable":["revive"],"settings":{"revive":{"rules":[{"name":"argument-limit","arguments":[` + n + `]}]}}}}`
	}
	type config struct{ file, text string }
	planned := func(c config) config {
		req := runRequest([]string{"a.go"}, 0)
		req.Config = []wire.Config{cfg(c.file, c.text)}
		r, err := newTest(t).Plan(req)
		if err != nil {
			t.Fatal(err)
		}
		place := r.Steps[len(r.Steps)-1].Run.Place
		return config{place[0].Path, string(place[0].Data.Data)}
	}
	then := config{".golangci.yml", limit("6")}
	for name, first := range map[string]config{
		"a .json file first":         {"golangci.json", limit("6")},
		"a .yml file with 6.0 first": {".golangci.yml", limit("6.0")},
	} {
		for how, load := range map[string]func(config) config{"as written": func(c config) config { return c }, "as planned": planned} {
			dir, cache := t.TempDir(), t.TempDir()
			for file, data := range map[string]string{
				"go.mod": "module example.test/p\n\ngo 1.22\n",
				"a.go":   "// Package p has one function.\npackage p\n\n// Seven takes seven arguments.\nfunc Seven(a, b, c, d, e, f, g int) {}\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			run := func(which string, c config, cache string) (string, int) {
				if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.text), 0o600); err != nil {
					t.Fatal(err)
				}
				out, code := runCached(t, tool, dir, c.file, cache)
				t.Logf("%s, %s, %s, %s: exit %d\n%s", name, how, which, c.file, code, out)
				return out, code
			}
			finds := func(out string, code int) bool { return code == 1 && strings.Contains(out, "max 6 but got 7") }
			run("first", load(first), cache)
			out, code := run("second", load(then), cache)
			if how == "as planned" && !finds(out, code) {
				t.Errorf("%s, %s: the second run did not find the seven arguments, exit %d:\n%s", name, how, code, out)
			}
			if how == "as written" && (code != 0 || strings.Contains(out, "max 6 but got")) {
				t.Errorf("%s, %s: the second run did not answer that there is nothing, exit %d:\n%s", name, how, code, out)
			}
			if out, code := run("second over an empty cache", load(then), t.TempDir()); !finds(out, code) {
				t.Errorf("%s, %s: over an empty cache the second config did not find the seven arguments, exit %d:\n%s", name, how, code, out)
			}
		}
	}
}
