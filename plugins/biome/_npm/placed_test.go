// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm, git and the npm registry, so go-tests
// does not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's
// own temp folder. The built script and config are those of the committed build case, which TestCases holds to what
// build writes: the complexity rule at 20.

package npmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

const presets = ".gragas/presets/biome/"

// over is a function of complexity 21, and under one of 1.
var (
	over  = "export function f(a: number) {\n" + strings.Repeat("  if (a) {\n", 6) + "    a++\n" + strings.Repeat("  }\n", 6) + "  return a\n}\n"
	under = "export function f(a: number) {\n  return a ? 1 : 2\n}\n"
)

type world struct {
	t         *testing.T
	dir, home string
	env       []string
}

// run runs a program in dir with a home of its own. A program that could not start fails the test, never skips it.
func (w *world) run(program string, args ...string) (int, string) {
	w.t.Helper()
	path, err := exec.LookPath(program)
	if err != nil {
		w.t.Fatalf("%s could not run: %v: the test needs node with npm, and git", program, err)
	}
	env := testkit.ChildEnv(w.t)
	env.Set(testkit.Home, w.home)
	own := env.Environ(append([]string{"PATH=" + os.Getenv("PATH"), "npm_config_cache=" + filepath.Join(w.home, "cache")}, w.env...)...)
	r := testkit.Program(path).Dir(w.dir).Env(own...).Run(args...)
	if r.Code < 0 {
		w.t.Fatalf("%s could not run: %s", program, r.Stderr)
	}
	return r.Code, r.Out()
}

func (w *world) ok(program string, args ...string) {
	w.t.Helper()
	if code, out := w.run(program, args...); code != 0 {
		w.t.Fatalf("%s %v exited %d:\n%s", program, args, code, out)
	}
}

func (w *world) write(name, data string) {
	w.t.Helper()
	file := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// locked installs the locked Biome in a temp folder.
func locked(t *testing.T) (string, string) {
	t.Helper()
	w := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		w.write(name, string(read(t, filepath.Join(trialLock("biome"), name))))
	}
	w.ok("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	return filepath.Join(w.dir, "node_modules"), w.home
}

// built are the files of a committed build case.
func built(t *testing.T, name string) map[string]string {
	t.Helper()
	var answer struct {
		OK struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(read(t, filepath.Join(trialCases("1.0.0"), name, "response.json")), &answer); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range answer.OK.Files {
		out[f.Path] = f.Text
	}
	return out
}

// TestTheBuiltScriptJudgesAProject: one repository, changed case by case, linted by the built script and the locked
// Biome.
func TestTheBuiltScriptJudgesAProject(t *testing.T) {
	modules, home := locked(t)
	files := built(t, "1-build")
	for name, c := range map[string]struct {
		add    map[string]string
		env    []string
		change func(string) string
		green  bool
		says   string
	}{
		"good":                                 {add: map[string]string{"src/a.ts": under}, green: true},
		"bad":                                  {add: map[string]string{"src/a.ts": over}, says: "noExcessiveCognitiveComplexity"},
		"a svelte file":                        {add: map[string]string{"src/a.svelte": "<script lang=\"ts\">\n" + over + "</script>\n"}, says: "noExcessiveCognitiveComplexity"},
		"an ESLint project with no Biome file": {add: map[string]string{"eslint.config.mjs": "export default []\n", "src/a.ts": over}, says: "noExcessiveCognitiveComplexity"},
		"a tsx":                                {add: map[string]string{"src/a.tsx": over}, says: "noExcessiveCognitiveComplexity"},
		"the project's own file at the root turns the linter off": {add: map[string]string{"src/a.ts": over, "biome.json": `{"linter":{"enabled":false}}`}, says: "noExcessiveCognitiveComplexity"},
		"a nested biome.json":                   {add: map[string]string{"web/a.ts": over, "web/biome.json": `{"linter":{"enabled":false}}`}, says: "noExcessiveCognitiveComplexity"},
		"a nested biome.jsonc":                  {add: map[string]string{"web/a.ts": over, "web/biome.jsonc": `{"linter":{"enabled":false}}`}, says: "noExcessiveCognitiveComplexity"},
		"a nested .biome.json":                  {add: map[string]string{"web/a.ts": over, "web/.biome.json": `{"linter":{"enabled":false}}`}, says: "noExcessiveCognitiveComplexity"},
		"a nested .biome.jsonc":                 {add: map[string]string{"web/a.ts": over, "web/.biome.jsonc": `{"linter":{"enabled":false}}`}, says: "noExcessiveCognitiveComplexity"},
		"bytes that are no UTF-8":               {add: map[string]string{"src/a.ts": under, "src/b.ts": "\xff\xfe\x00f\x00"}, says: "error"},
		"a file that does not parse":            {add: map[string]string{"src/a.ts": "export function (\n"}, says: "error"},
		"a capital ending":                      {add: map[string]string{"src/a.ts": under, "src/b.TS": over}, says: "capital letters"},
		"a presets folder below the root":       {add: map[string]string{"web/.gragas/presets/a.ts": over}, says: "noExcessiveCognitiveComplexity"},
		"no code file":                          {add: map[string]string{"README.md": "x\n"}},
		"an ignore comment left open":           {add: map[string]string{"src/a.ts": "// biome-ignore-start lint: x\n" + under}, says: "biome:"},
		"another program named for Biome's":     {add: map[string]string{"src/a.ts": over}, env: []string{"BIOME_BINARY=not-biome"}, says: "noExcessiveCognitiveComplexity"},
		"a rule's name that is none of Biome's": {add: map[string]string{"src/a.ts": under}, change: func(s string) string { return strings.ReplaceAll(s, "noExcessiveCognitiveComplexity", "noSuchRule") }, says: "error"},
		"a number of 25": {add: map[string]string{"src/a.ts": over}, change: func(s string) string {
			return strings.Replace(s, `"maxAllowedComplexity": 20`, `"maxAllowedComplexity": 25`, 1)
		}, green: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: home, env: c.env}
			for file, text := range files {
				if file == "rules.json" && c.change != nil {
					text = c.change(text)
				}
				w.write(presets+file, text)
			}
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write(".gitignore", "node_modules\n")
			for file, text := range c.add {
				w.write(file, text)
			}
			w.ok("git", "init", "-q")
			w.ok("git", "add", "-A", ".")
			code, out := w.run("node", presets+"run.mjs", "--config-path", presets+"rules.json")
			if (code == 0) != c.green || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, want green %v and %q in:\n%s", code, c.green, c.says, out)
			}
			// A project with no Biome file gets none, and one with its own keeps it as it was.
			for _, name := range []string{"biome.json", "biome.jsonc", ".biome.json", ".biome.jsonc"} {
				got, err := os.ReadFile(filepath.Join(w.dir, name))
				switch own, had := c.add[name]; {
				case !had && !os.IsNotExist(err):
					t.Errorf("%s is there after the run: %v", name, err)
				case had && string(got) != own:
					t.Errorf("%s after the run is %q, want %q: %v", name, got, own, err)
				}
			}
		})
	}
}

// TestAProjectsOwnLineHoldsOneFile: the files built for a project whose own line holds src/a.ts to 21.
func TestAProjectsOwnLineHoldsOneFile(t *testing.T) {
	modules, home := locked(t)
	files := built(t, "7-build")
	// A function of complexity 28.
	above := "export function f(a: number) {\n" + strings.Repeat("  if (a) {\n", 7) + "    a++\n" + strings.Repeat("  }\n", 7) + "  return a\n}\n"
	for name, c := range map[string]struct {
		add     map[string]string
		expires string
		green   bool
		says    string
	}{
		"the named file at its number":   {add: map[string]string{"src/a.ts": over}, green: true},
		"the named file over it":         {add: map[string]string{"src/a.ts": above}, says: "noExcessiveCognitiveComplexity"},
		"another file over the rules'":   {add: map[string]string{"src/a.ts": over, "src/b.ts": over}, says: "noExcessiveCognitiveComplexity"},
		"the same path deeper":           {add: map[string]string{"src/a.ts": under, "web/src/a.ts": over}, says: "noExcessiveCognitiveComplexity"},
		"an expired line":                {add: map[string]string{"src/a.ts": over}, expires: "2000-01-31", says: "expired"},
		"a line for a file that is gone": {add: map[string]string{"src/b.ts": under}, says: "which is no file"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: home}
			for file, text := range files {
				if c.expires != "" {
					text = strings.Replace(text, `"expires":"2999-01-31"`, `"expires":"`+c.expires+`"`, 1)
				}
				w.write(presets+file, text)
			}
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write(".gitignore", "node_modules\n")
			for file, text := range c.add {
				w.write(file, text)
			}
			w.ok("git", "init", "-q")
			w.ok("git", "add", "-A", ".")
			code, out := w.run("node", presets+"run.mjs", "--config-path", presets+"rules.json")
			if (code == 0) != c.green || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, want green %v and %q in:\n%s", code, c.green, c.says, out)
			}
		})
	}
}

// TestAnEntryReachesItsFilesAlone: the files built for a root package with the exempt gen/**, the packages app/[id]
// at 28 and lib with the files lib/src/**, and the rule left out in web.
func TestAnEntryReachesItsFilesAlone(t *testing.T) {
	modules, home := locked(t)
	files := built(t, "8-build")
	// A function of complexity 36.
	above := "export function f(a: number) {\n" + strings.Repeat("  if (a) {\n", 8) + "    a++\n" + strings.Repeat("  }\n", 8) + "  return a\n}\n"
	for name, c := range map[string]struct {
		file, code string
		green      bool
	}{
		"outside the folder it is left out in":   {file: "src/a.ts", code: over},
		"in the folder it is left out in":        {file: "web/a.ts", code: over, green: true},
		"an exempt file":                         {file: "gen/a.ts", code: over, green: true},
		"in a package's glob below the root":     {file: "lib/src/a.ts", code: over},
		"outside a package's glob":               {file: "lib/a.ts", code: over, green: true},
		"a folder named as a glob, at its level": {file: "app/[id]/a.ts", code: over, green: true},
		"a folder named as a glob, over it":      {file: "app/[id]/a.ts", code: above},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: home}
			for file, text := range files {
				w.write(presets+file, text)
			}
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write(".gitignore", "node_modules\n")
			w.write(c.file, c.code)
			// A file the rules pass, so that no case is green for having no file.
			w.write("src/b.ts", under)
			w.ok("git", "init", "-q")
			w.ok("git", "add", "-A", ".")
			code, out := w.run("node", presets+"run.mjs", "--config-path", presets+"rules.json")
			if (code == 0) != c.green || !c.green && !strings.Contains(out, "noExcessiveCognitiveComplexity") {
				t.Errorf("exit %d, want green %v:\n%s", code, c.green, out)
			}
		})
	}
	// Two rules of one key, the second for web/src alone and left out in web: the first still holds there. And a glob
	// that names a folder reaches the files in it.
	for name, build := range map[string]struct{ of, file string }{
		"another rule of the key left out": {"9-build", "web/src/a.ts"},
		"a glob that names a folder":       {"10-build", "src/a.ts"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: home}
			for file, text := range built(t, build.of) {
				w.write(presets+file, text)
			}
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write(".gitignore", "node_modules\n")
			w.write(build.file, over)
			w.ok("git", "init", "-q")
			w.ok("git", "add", "-A", ".")
			code, out := w.run("node", presets+"run.mjs", "--config-path", presets+"rules.json")
			if code == 0 || !strings.Contains(out, "noExcessiveCognitiveComplexity") {
				t.Errorf("exit %d, want red:\n%s", code, out)
			}
		})
	}
}

// TestTheScriptTakesItsWordsAlone: the run line names the config, and the script is red on any other words, before it
// looks for Biome.
func TestTheScriptTakesItsWordsAlone(t *testing.T) {
	files := built(t, "1-build")
	for name, words := range map[string][]string{
		"no word":                 {},
		"a missing path":          {"--config-path"},
		"another word":            {"--config", presets + "rules.json"},
		"another path":            {"--config-path", "rules.json"},
		"a word behind the right": {"--config-path", presets + "rules.json", "--fix"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
			for file, text := range files {
				w.write(presets+file, text)
			}
			code, out := w.run("node", append([]string{presets + "run.mjs"}, words...)...)
			if code == 0 || !strings.Contains(out, "the words are --config-path") {
				t.Errorf("exit %d:\n%s", code, out)
			}
		})
	}
}

// TestTheRunsReportNamesItsFiles: the run of the committed plan case names each file by its path under the scratch
// folder, which findings cuts the folder from.
func TestTheRunsReportNamesItsFiles(t *testing.T) {
	modules, home := locked(t)
	var plan struct {
		OK struct {
			Steps []struct {
				Argv  []string
				Place []struct {
					Path string
					Data struct{ Text string }
				}
			}
		}
	}
	if err := json.Unmarshal(read(t, filepath.Join(trialCases("1.0.0"), "4-plan", "response.json")), &plan); err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, dir: testkit.TempDir(t), home: home}
	for _, f := range plan.OK.Steps[0].Place {
		w.write(f.Path, f.Data.Text)
	}
	w.write("a.ts", over)
	args := []string{filepath.Join(modules, "@biomejs", "biome", "bin", "biome")}
	for _, a := range plan.OK.Steps[0].Argv {
		args = append(args, strings.ReplaceAll(a, "{scratch}", filepath.ToSlash(w.dir)))
	}
	code, out := w.run("node", args...)
	var report struct {
		Diagnostics []struct {
			Category string
			Location struct{ Path string }
		}
	}
	at := strings.Index(out, `{"summary"`)
	if at < 0 || json.NewDecoder(strings.NewReader(out[at:])).Decode(&report) != nil || len(report.Diagnostics) != 1 {
		t.Fatalf("exit %d, no report with one diagnostic in:\n%s", code, out)
	}
	got := report.Diagnostics[0]
	named := strings.TrimPrefix(strings.TrimPrefix(got.Location.Path, filepath.ToSlash(w.dir)+"/"), "./")
	if code != 1 || named != "a.ts" || got.Category != "lint/complexity/noExcessiveCognitiveComplexity" {
		t.Errorf("exit %d, %q on %q:\n%s", code, got.Category, got.Location.Path, out)
	}
}

// trialCases and trialLock are where the built files and the lock of the release on trial stand.
func trialCases(bundle string) string {
	if dir := os.Getenv("TRIAL_CASES"); dir != "" {
		return dir
	}
	return filepath.Join("..", bundle, "testdata", "cases")
}

func trialLock(tool string) string {
	if dir := os.Getenv("TRIAL_LOCK"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", "..", "tools", tool)
}

// TestTrialInstallsTheReleaseAsked: the lock installs the release the built files were written for.
func TestTrialInstallsTheReleaseAsked(t *testing.T) {
	install := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		install.write(name, string(read(t, filepath.Join(trialLock("biome"), name))))
	}
	if code, out := install.run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	var installed struct{ Version string }
	if err := json.Unmarshal(read(t, filepath.Join(install.dir, "node_modules", filepath.FromSlash("@biomejs/biome"), "package.json")), &installed); err != nil {
		t.Fatal(err)
	}
	if installed.Version != os.Getenv("TRIAL_VERSION") {
		t.Fatalf("installed %q, want %q", installed.Version, os.Getenv("TRIAL_VERSION"))
	}
	t.Logf("installed @biomejs/biome %s", installed.Version)
}

// TestTrialARuleTheReleaseLacksIsNotNamed: a rule that 2.6.9 brought. On an older release the built files leave it
// out, so the run is not red for its name and the other rule still holds.
func TestTrialARuleTheReleaseLacksIsNotNamed(t *testing.T) {
	modules, home := locked(t)
	files := built(t, "later-build")
	has := os.Getenv("TRIAL_VERSION") != "2.6.7"
	deletes := "export function f(a: number[]) {\n  delete a[0]\n}\n"
	for name, c := range map[string]struct {
		code  string
		green bool
		says  string
	}{
		"a clean file":              {code: under, green: true},
		"over the complexity":       {code: over, says: "noExcessiveCognitiveComplexity"},
		"what the later rule finds": {code: deletes, green: !has, says: map[bool]string{true: "noArrayDelete"}[has]},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: home}
			for file, text := range files {
				w.write(presets+file, text)
			}
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write(".gitignore", "node_modules\n")
			w.write("src/a.ts", c.code)
			w.ok("git", "init", "-q")
			w.ok("git", "add", "-A", ".")
			code, out := w.run("node", presets+"run.mjs", "--config-path", presets+"rules.json")
			if (code == 0) != c.green || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, want green %v and %q in:\n%s", code, c.green, c.says, out)
			}
			t.Logf("exit %d:\n%s", code, out)
		})
	}
}
