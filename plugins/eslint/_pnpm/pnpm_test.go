// This test is the Taskfile's plugins-pnpm member, which the push tier and CI run as a job of its own: it needs node
// with corepack and the npm registry, and it takes seconds the Go tests do not. The folder's leading underscore keeps
// it out of `./...`, so go-tests does not run it, and the member names it. Corepack's home, the pnpm store and HOME
// are all in the test's own temp folder.

package pnpmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// pnpm runs `corepack pnpm <args>` in dir, with a home of its own so no user config is read, and gives the exit code
// and the output. The fixture's packageManager pins pnpm, so corepack runs that one. A command that could not start is
// a failure of the test, never a skip.
func pnpm(t *testing.T, dir, home string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command("corepack", append([]string{"pnpm"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "COREPACK_HOME="+filepath.Join(home, "corepack"),
		"COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "COREPACK_ENABLE_AUTO_PIN=0", "CI=true", "NODE_AUTH_TOKEN=", "npm_config_store_dir="+filepath.Join(home, "store"))
	out, err := cmd.CombinedOutput()
	if err == nil {
		return 0, string(out)
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), string(out)
	}
	t.Fatalf("corepack pnpm %s could not run: %v: the test needs node with corepack on the PATH", strings.Join(args, " "), err)
	return 0, ""
}

// presetOfCase is the one preset file a preset case of a bundle answers with.
func presetOfCase(t *testing.T, bundle, name string) string {
	t.Helper()
	answer, err := os.ReadFile(filepath.Join("..", bundle, "testdata", "cases", name, "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer, &resp); err != nil || len(resp.Ok.Files) != 1 {
		t.Fatalf("case %s's response is not one preset file: %v: %s", name, err, answer)
	}
	return resp.Ok.Files[0].Text
}

// TestPresetRunsUnderPnpmIsolated: the preset the plugin writes is spread by a project's eslint.config in a pnpm project
// that links each package apart (isolated, no hoisting), with the lockfile frozen. ESLint passes the good file, and
// fails the bad one with the rule of the registered plugin. The control is the same project with the preset's
// registration taken out: ESLint cannot find the plugin.
func TestPresetRunsUnderPnpmIsolated(t *testing.T) {
	// The preset is the text of case 19 of the 3.0.0 bundle: `gragas plugin test` holds that file to the plugin's own
	// answer to the case's request (C10), so it is what the plugin writes.
	answer, err := os.ReadFile(filepath.Join("..", "3.0.0", "testdata", "cases", "19-preset", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer, &resp); err != nil || len(resp.Ok.Files) != 1 {
		t.Fatalf("case 19's response is not one preset file: %v: %s", err, answer)
	}
	preset := resp.Ok.Files[0].Text
	if !strings.Contains(preset, `"plugins": {`) {
		t.Fatalf("case 19's preset registers no plugin:\n%s", preset)
	}
	files, err := os.ReadDir("fixture")
	if err != nil {
		t.Fatal(err)
	}
	project, home := t.TempDir(), t.TempDir()
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join("fixture", f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, f.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	npmrc, _ := os.ReadFile(filepath.Join(project, ".npmrc"))
	if !strings.Contains(string(npmrc), "node-linker=isolated") || !strings.Contains(string(npmrc), "hoist=false") {
		t.Fatalf("the fixture's .npmrc does not hold the isolated linker with no hoisting:\n%s", npmrc)
	}
	write := func(text string) {
		if err := os.WriteFile(filepath.Join(project, "gragas.eslint.config.js"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(preset)
	if code, out := pnpm(t, project, home, "install", "--frozen-lockfile"); code != 0 {
		t.Fatalf("pnpm install --frozen-lockfile exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "good.js"); code != 0 {
		t.Fatalf("eslint on the good file exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.js"); code != 1 || !strings.Contains(out, "@typescript-eslint/no-array-constructor") {
		t.Fatalf("eslint on the bad file exited %d, and wants 1 with the rule named:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "typed.ts"); code != 0 {
		t.Fatalf("eslint on the TypeScript file with type syntax exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.ts"); code != 1 || !strings.Contains(out, "@typescript-eslint/no-array-constructor") {
		t.Fatalf("eslint on the bad TypeScript file exited %d, and wants 1 with the rule named:\n%s", code, out)
	}
	// A core rule on a TypeScript and a TSX file, parsed by what the preset sets.
	for _, f := range []string{"var.ts", "var.tsx"} {
		if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", f); code != 1 || !strings.Contains(out, "no-var") || strings.Contains(out, "Parsing error") {
			t.Fatalf("eslint on %s exited %d, and wants 1 with no-var named:\n%s", f, code, out)
		}
	}
	// A rule switched off: ESLint loads the preset of case 25 of the 3.2.0 bundle and reports nothing for the file no-var
	// fails above. The control is the same text with the word the plugin wrote before, for which ESLint refuses the file.
	off := presetOfCase(t, "3.2.0", "25-preset")
	write(off)
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "var.ts"); code != 0 {
		t.Fatalf("eslint with no-var off exited %d:\n%s", code, out)
	}
	zero := strings.Replace(off, `"off"`, `"0"`, 1)
	if zero == off {
		t.Fatalf("case 25's preset holds no rule written off:\n%s", off)
	}
	write(zero)
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "var.ts"); code != 2 || !strings.Contains(out, "no-var") {
		t.Fatalf("eslint on a severity written \"0\" exited %d, and wants 2 with the rule named:\n%s", code, out)
	}
	write(preset)
	// The data file of the rules that need types is what the installed package says of itself.
	script, err := os.ReadFile("typed_rules.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "typed_rules.mjs"), script, 0o644); err != nil {
		t.Fatal(err)
	}
	held, err := os.ReadFile(filepath.Join("..", "typed_rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	if code, out := pnpm(t, project, home, "exec", "node", "typed_rules.mjs"); code != 0 || out != string(held) {
		t.Fatalf("typed_rules.json is not what the installed typescript-eslint says (exit %d): make it again with typed_rules.mjs:\n%s", code, out)
	}
	// The lists of the other plugins' rules are what the installed packages hold.
	script, err = os.ReadFile("listed_rules.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "listed_rules.mjs"), script, 0o644); err != nil {
		t.Fatal(err)
	}
	listed, err := os.ReadFile("listed_rules.json")
	if err != nil {
		t.Fatal(err)
	}
	if code, out := pnpm(t, project, home, "exec", "node", "listed_rules.mjs"); code != 0 || out != string(listed) {
		t.Fatalf("listed_rules.json is not what the installed plugins say (exit %d): they print:\n%s", code, out)
	}
	control := regexp.MustCompile(`(?s)    "plugins": \{.*?\n    \},\n`).ReplaceAllString(preset, "")
	if control == preset {
		t.Fatal("the control changed nothing")
	}
	write(control)
	code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.js")
	if code != 2 || !strings.Contains(out, "could not find plugin") {
		t.Fatalf("the control without the registration exited %d, and wants 2 with the plugin not found:\n%s", code, out)
	}
}
