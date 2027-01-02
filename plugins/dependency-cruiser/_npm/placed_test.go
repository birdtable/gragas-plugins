// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm and the npm registry, so go-tests does
// not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's own
// temp folder. The placed file is that of the committed build case, which TestCases holds to what build writes.

package npmcheck

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// run runs a program in dir with a home of its own, and gives the exit code and both streams. A program that could not
// start fails the test, never skips it.
func run(t *testing.T, dir, home, program string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "npm_config_cache=" + filepath.Join(home, "cache")}
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	t.Fatalf("%s %s could not run: %v: the test needs node with npm on the PATH", program, strings.Join(args, " "), err)
	return 0, ""
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// install puts the locked packages of tools/<name> into dir.
func install(t *testing.T, dir, home, name string) {
	t.Helper()
	for _, file := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", name, file))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, file), string(b))
	}
	if code, out := run(t, dir, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci of %s exited %d:\n%s", name, code, out)
	}
}

// TestAProjectReadsThePlacedFile: a made-up project whose own config extends the placed file is red on a bad example
// under the locked dependency-cruiser. Risk: a built file the project's config does not read, comment line and all.
// Planted failure: the same project without the line passes the bad example, so it is the line that brings the rules.
//
// Then TypeScript, the one tools/eslint locks, is installed in a folder above the tool's, where the tool's own require
// finds it: a cycle made by `import type` alone is red, and the same files without it are green. The project's own
// options win over the placed file's key by key: with tsPreCompilationDeps set to false the bad example is green, and
// an options block with another key alone keeps ours.
func TestAProjectReadsThePlacedFile(t *testing.T) {
	above, home := t.TempDir(), t.TempDir()
	tool := filepath.Join(above, "cruiser")
	install(t, tool, home, "dependency-cruiser")
	// The program is the one the adapter runs, depcruise, by the package's own word for its file.
	module := filepath.Join(tool, "node_modules", "dependency-cruiser")
	var manifest struct{ Bin map[string]string }
	b, err := os.ReadFile(filepath.Join(module, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &manifest); err != nil || manifest.Bin["depcruise"] == "" {
		t.Fatalf("the package names no depcruise (%v): %v", err, manifest.Bin)
	}
	bin := filepath.Join(module, filepath.FromSlash(manifest.Bin["depcruise"]))

	var built struct {
		OK struct {
			Files []struct{ Path, Text string }
			Lines []struct{ File, At, Target string }
		}
	}
	answer, err := os.ReadFile(filepath.Join("..", "5.0.0", "testdata", "cases", "11-build", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(answer, &built); err != nil {
		t.Fatal(err)
	}
	if len(built.OK.Files) != 1 || len(built.OK.Lines) != 1 || built.OK.Lines[0].At != "/extends" {
		t.Fatalf("11-build places %d files and adds the lines %v, want one file and one line at /extends", len(built.OK.Files), built.OK.Lines)
	}
	placed, line := built.OK.Files[0], built.OK.Lines[0]
	withLine, err := json.Marshal(map[string]any{"extends": []string{line.Target}})
	if err != nil {
		t.Fatal(err)
	}
	const without = `{"forbidden":[]}`

	cycle := map[string]string{
		"src/a.js": "import { b } from \"./b.js\";\nexport const a = () => b;\n",
		"src/b.js": "import { a } from \"./a.js\";\nexport const b = () => a;\n",
	}
	type example struct {
		name, config string
		sources      map[string]string
		red          bool
		// says is the rule the output names, "" where it names none.
		says string
		// cruised is what a green run says it cruised, so that it is one that read the files.
		cruised string
	}
	examples := []example{
		{"a bad example", string(withLine), cycle, true, "no-circular", ""},
		{"a good example", string(withLine), map[string]string{
			"src/a.js": "import { b } from \"./b.js\";\nexport const a = () => b;\n",
			"src/b.js": "export const b = 1;\n",
		}, false, "", ""},
		{"a bad example without the line", without, cycle, false, "", ""},
		{"a cycle outside the rule's from", string(withLine), map[string]string{
			"src/c.js": "export const c = 1;\n",
			"lib/a.js": cycle["src/a.js"],
			"lib/b.js": cycle["src/b.js"],
		}, false, "", ""},
		{"a rule on trial warns alone", string(withLine), map[string]string{
			"src/a.js": "import \"./gone.js\";\n",
		}, false, "not-to-unresolvable", ""},
	}

	const a = "import type { B } from \"./b\";\nexport type A = { b?: B };\n"
	typeCycle := map[string]string{"src/a.ts": a, "src/b.ts": "import type { A } from \"./a\";\nexport type B = { a?: A };\n"}
	noCycle := map[string]string{"src/a.ts": a, "src/b.ts": "export type B = { n?: number };\n"}
	with := func(options string) string {
		return strings.TrimSuffix(string(withLine), "}") + `,"options":` + options + `}`
	}
	typed := []example{
		{"a cycle by import type alone", string(withLine), typeCycle, true, "no-circular", ""},
		{"the same files without the cycle", string(withLine), noCycle, false, "", "2 modules, 1 dependencies cruised"},
		{"the option off", with(`{"tsPreCompilationDeps":false}`), typeCycle, false, "", "2 modules, 0 dependencies cruised"},
		{"another option alone", with(`{"exclude":"^src/gone"}`), typeCycle, true, "no-circular", ""},
		{"the other option holds too", with(`{"exclude":"^src/b"}`), typeCycle, false, "", "1 modules, 0 dependencies cruised"},
	}
	check := func(c example) {
		project := t.TempDir()
		write(t, filepath.Join(project, ".gragas", "presets", "dependency-cruiser", placed.Path), placed.Text)
		write(t, filepath.Join(project, line.File), c.config)
		roots := []string{"src"}
		for name, source := range c.sources {
			write(t, filepath.Join(project, name), source)
		}
		if _, err := os.Stat(filepath.Join(project, "lib")); err == nil {
			roots = append(roots, "lib")
		}
		code, out := run(t, project, home, "node", append([]string{bin, "--config", line.File, "--output-type", "err"}, roots...)...)
		t.Logf("%s: config %s, exit %d:\n%s", c.name, c.config, code, out)
		if red := code != 0; red != c.red {
			t.Errorf("%s: dependency-cruiser exited %d, want red %v:\n%s", c.name, code, c.red, out)
		}
		if named := strings.Contains(out, "no-circular") || strings.Contains(out, "not-to-unresolvable"); named != (c.says != "") || !strings.Contains(out, c.says) {
			t.Errorf("%s: want the output to name %q:\n%s", c.name, c.says, out)
		}
		if !strings.Contains(out, c.cruised) {
			t.Errorf("%s: want the run to say %q:\n%s", c.name, c.cruised, out)
		}
	}
	for _, c := range examples {
		check(c)
	}
	install(t, above, home, "eslint")
	for _, c := range typed {
		check(c)
	}
}
