// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm and the npm registry, so go-tests does
// not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's own
// temp folder.

package npmcheck

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// run runs a program in dir with a home of its own, and gives the exit code and the output. A program that could not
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

// TestAProjectReadsThePlacedFile: a made-up project whose tsconfig.json extends the placed file is red on a bad
// example, under the locked TypeScript. Risk: a built file the project's own config does not read. Planted failure:
// the same project without the line passes the bad example, so it is the line that brings the option.
func TestAProjectReadsThePlacedFile(t *testing.T) {
	tool, home := t.TempDir(), t.TempDir()
	// TypeScript of the version tsc's manifest installs, from the lock the eslint plugin's tools hold.
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "eslint", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	bin := filepath.Join(tool, "node_modules", "typescript", "bin", "tsc")
	placed, err := os.ReadFile("tsconfig.json")
	if err != nil {
		t.Fatal(err)
	}
	const (
		line = `{"extends": "./.gragas/presets/tsc/tsconfig.json", "files": ["index.ts"]}`
		none = `{"files": ["index.ts"]}`
		bad  = "export function one(): number {\n  const unused = 2;\n  return 1;\n}\n"
		good = "export function one(): number {\n  return 1;\n}\n"
	)
	for _, c := range []struct {
		name, config, source string
		red                  bool
	}{
		{"a bad example", line, bad, true},
		{"a good example", line, good, false},
		{"a bad example without the line", none, bad, false},
	} {
		project := t.TempDir()
		write(t, filepath.Join(project, ".gragas", "presets", "tsc", "tsconfig.json"), string(placed))
		write(t, filepath.Join(project, "tsconfig.json"), c.config)
		write(t, filepath.Join(project, "index.ts"), c.source)
		code, out := run(t, project, home, "node", bin, "--noEmit")
		if red := code != 0; red != c.red || c.red && !strings.Contains(out, "TS6133") {
			t.Errorf("%s: tsc exited %d, want red %v:\n%s", c.name, code, c.red, out)
		}
	}

	// The second file, run as the manifest prints it: a project whose config names no files is read as in its own
	// run, the option it names reports, and no build info is left.
	second, err := os.ReadFile("tsc.shown.rsp")
	if err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	placedAs := filepath.Join(".gragas", "presets", "tsc", "tsc.shown.rsp")
	write(t, filepath.Join(project, placedAs), string(second))
	write(t, filepath.Join(project, "tsconfig.json"), `{"compilerOptions": {"incremental": true}}`)
	write(t, filepath.Join(project, "index.ts"), bad)
	code, out := run(t, project, home, "node", bin, "--noEmit", "@"+placedAs)
	if code == 0 || !strings.Contains(out, "TS6133") {
		t.Errorf("the second file: tsc exited %d, want TS6133:\n%s", code, out)
	}
	if left, err := filepath.Glob(filepath.Join(project, "*.tsbuildinfo")); err != nil || len(left) != 0 {
		t.Errorf("the second run left %v (%v)", left, err)
	}
}
