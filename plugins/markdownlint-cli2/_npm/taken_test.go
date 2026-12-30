// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm and the npm registry, so go-tests does
// not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's own
// temp folder.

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

const builtPath = ".gragas/presets/markdownlint-cli2/shared.markdownlint.jsonc"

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

// builtOfCase is the one built file a build case of the bundle answers with.
func builtOfCase(t *testing.T, name string) string {
	t.Helper()
	answer, err := os.ReadFile(filepath.Join("..", "4.0.1", "testdata", "cases", name, "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer, &resp); err != nil || len(resp.Ok.Files) != 1 {
		t.Fatalf("case %s's response is not one built file: %v: %s", name, err, answer)
	}
	return resp.Ok.Files[0].Text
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

// TestTheLineBuildGivesBringsTheBuiltRules: in a project as gragas leaves it, the built file under .gragas/ and the
// config taking it in by the line, the pinned markdownlint-cli2 has the built rules and no other, a rule switched off
// beside the line is off, and without the line the tool's own defaults are back.
func TestTheLineBuildGivesBringsTheBuiltRules(t *testing.T) {
	tool, home := t.TempDir(), t.TempDir()
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "markdownlint-cli2", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	bin := filepath.Join(tool, "node_modules", "markdownlint-cli2", "markdownlint-cli2-bin.mjs")
	// bad.md misses MD040, which the built file sets, and MD010, which it leaves off.
	const bad = "# Title\n\nA\ttab.\n\n```\ncode\n```\n"

	for _, c := range []struct{ name, file, open, shut string }{
		{"a rules file", ".markdownlint.jsonc", `{"extends": "` + builtPath + `"`, "}"},
		{"the tool's own file", ".markdownlint-cli2.jsonc", `{"config": {"extends": "./` + builtPath + `"`, "}}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			project := t.TempDir()
			write(t, filepath.Join(project, filepath.FromSlash(builtPath)), builtOfCase(t, "30-build"))
			write(t, filepath.Join(project, "bad.md"), bad)
			lint := func(config string) (int, string) {
				write(t, filepath.Join(project, c.file), config)
				return run(t, project, home, "node", bin, "bad.md")
			}
			if code, out := lint(c.open + c.shut); code != 1 || !strings.Contains(out, "MD040") || strings.Contains(out, "MD010") {
				t.Fatalf("with the line it exited %d, and wants 1 with MD040 and no MD010:\n%s", code, out)
			}
			if code, out := lint(c.open + `, "MD040": false` + c.shut); code != 0 {
				t.Fatalf("with MD040 off beside the line it exited %d:\n%s", code, out)
			}
			if code, out := lint("{}"); !strings.Contains(out, "MD010") {
				t.Fatalf("without the line it exited %d and wants MD010:\n%s", code, out)
			}
		})
	}
}

// TestOneRuleByIDAndByAliasOverTheBuiltFile: the pinned tool's merge of the built file and the project's keys, where
// the order of the keys decides. Both files name MD001, and the project's names it by its alias too, before the id. A key
// both files hold keeps the built file's place, so the alias comes after it and the rule is off. compare takes the weaker
// of both orders, so it holds either way; this row says which one the tool takes.
func TestOneRuleByIDAndByAliasOverTheBuiltFile(t *testing.T) {
	tool, home := t.TempDir(), t.TempDir()
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "markdownlint-cli2", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	bin := filepath.Join(tool, "node_modules", "markdownlint-cli2", "markdownlint-cli2-bin.mjs")
	project := t.TempDir()
	write(t, filepath.Join(project, filepath.FromSlash(builtPath)), `{"default": false, "MD001": true}`)
	write(t, filepath.Join(project, "bad.md"), "# Title\n\n### Three\n")
	lint := func(own string) (int, string) {
		write(t, filepath.Join(project, ".markdownlint.jsonc"), `{"extends": "`+builtPath+`"`+own+`}`)
		return run(t, project, home, "node", bin, "bad.md")
	}
	if code, out := lint(""); code != 1 || !strings.Contains(out, "MD001") {
		t.Fatalf("with the built file alone it exited %d, and wants 1 with MD001:\n%s", code, out)
	}
	if code, out := lint(`, "heading-increment": false, "MD001": true`); code != 0 {
		t.Fatalf("with the alias off before the id it exited %d, and wants 0:\n%s", code, out)
	}
}
