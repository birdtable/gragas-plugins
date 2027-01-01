package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var warnings = rules{severityKey: {level: wire.SeverityError, from: "warning"}}

// held is the map the testdata file name holds.
func held(t *testing.T, name string) map[string]string {
	t.Helper()
	var out map[string]string
	if err := json.Unmarshal(testdata(t, name), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func testdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// remove takes the file name out of the folder dir.
func remove(t *testing.T, dir, name string) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := confine.Remove(root, name); err != nil {
		t.Fatal(err)
	}
}

// world is a repository, and a PATH with the stand-in first.
type world struct {
	t        *testing.T
	dir, bin string
	git      string
	env      []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("did not run: no git on the PATH")
	}
	w := &world{t: t, dir: testkit.TempDir(t), bin: testkit.TempDir(t), git: git}
	w.tool("shellcheck", string(testdata(t, "shellcheck-stub")))
	// The clean environment holds no GIT_ or SHELLCHECK_ variable of the test's own.
	w.env = []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"PATH=" + w.bin + string(os.PathListSeparator) + os.Getenv("PATH")}
	w.run(w.git, "init", "--quiet")
	return w
}

func (w *world) tool(name, text string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.bin, name), []byte(text), 0o700); err != nil { //nolint:gosec // the stand-in is run
		w.t.Fatal(err)
	}
}

func (w *world) run(name string, args ...string) {
	w.t.Helper()
	if r := testkit.Program(name).Dir(w.dir).Env(w.env...).Run(args...); r.Code != 0 {
		w.t.Fatalf("%s %q: exit %d %s", name, args, r.Code, r.Out())
	}
}

// write writes a file, and tracks it.
func (w *world) write(name, text string) {
	w.t.Helper()
	full := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.run(w.git, "add", "--", name)
}

// lint places the built script and runs it with sh from the folder in.
func (w *world) lint(sh string, set rules, in string, env ...string) (string, error) {
	w.t.Helper()
	at := filepath.Join(testkit.TempDir(w.t), scriptName)
	if err := os.WriteFile(at, []byte(script(set)), 0o600); err != nil {
		w.t.Fatal(err)
	}
	r := testkit.Program(sh).Dir(filepath.Join(w.dir, in)).Env(append(slices.Clone(w.env), env...)...).Run(at)
	if r.Code < 0 {
		w.t.Fatalf("%s: %s", sh, r.Stderr)
	}
	if r.Code != 0 {
		return r.Out(), fmt.Errorf("exit status %d", r.Code)
	}
	return r.Out(), nil
}

// shells are those the script is held under: the system's sh, and dash where there is one.
func shells(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, name := range []string{"sh", "dash"} {
		if p, err := exec.LookPath(name); err == nil {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		t.Skip("did not run: no shell on the PATH")
	}
	return out
}

// given is the files the stand-in was handed.
func given(out string) []string {
	_, after, _ := strings.Cut(out, " -- ")
	call, _, _ := strings.Cut(after, "\nran ")
	files := strings.Split(" "+strings.TrimSuffix(call, "\n"), " ./")[1:]
	slices.Sort(files)
	return files
}

// TestTheScriptTakesEveryShellFile: by the ending or by the first line, read as shellcheck reads it.
func TestTheScriptTakesEveryShellFile(t *testing.T) {
	w := newWorld(t)
	byLine := held(t, "first-lines.json")
	byEnding := []string{"a.sh", "a.bash", "a.bats", "a.dash", "a.ksh", "UP.SH", ".envrc", "a b.sh", "new\nline.sh", "-x.sh"}
	var want []string
	for name, text := range byLine {
		w.write(name, text)
		want = append(want, name)
	}
	for _, name := range byEnding {
		w.write(name, "true\n")
		want = append(want, name)
	}
	w.write(".gragas/presets/shellcheck/run.sh", "BAD\n")
	texts := held(t, "texts.json")
	w.write("py", texts["python"])
	w.write("later", texts["a first line too late"])
	w.write("empty", "")
	testkit.Link(t, "a.sh", filepath.Join(w.dir, "link.sh"))
	w.run(w.git, "add", "--", "link.sh")
	if err := os.WriteFile(filepath.Join(w.dir, "untracked.sh"), []byte("BAD\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A line of git's that calls a script binary does not hide it.
	w.write(".gitattributes", "plain binary\n")
	slices.Sort(want)
	for _, sh := range shells(t) {
		out, err := w.lint(sh, warnings, "deep")
		if err != nil || !strings.Contains(out, "shellcheck 0.12.0: 10 files taken by their ending, 18 by their first line") {
			t.Errorf("%s: %v %q", sh, err, out)
		}
		if got := given(out); !slices.Equal(got, want) {
			t.Errorf("%s gave %q, want %q", sh, got, want)
		}
	}
}

// TestABadScriptWithoutAnEndingTurnsTheRunRed: and the mended one leaves it green.
func TestABadScriptWithoutAnEndingTurnsTheRunRed(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	texts := held(t, "texts.json")
	for _, sh := range shells(t) {
		w.write("bin/publish", texts["sh bad"])
		if out, err := w.lint(sh, warnings, ""); err == nil {
			t.Errorf("%s: a bad script is green: %q", sh, out)
		}
		w.write("bin/publish", texts["sh true"])
		if out, err := w.lint(sh, warnings, ""); err != nil {
			t.Errorf("%s: the mended script is red: %v %q", sh, err, out)
		}
	}
}

// TestTheRunTakesItsFlagsAlone: nothing of the environment and no file of the project adds one.
func TestTheRunTakesItsFlagsAlone(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	w.write(".shellcheckrc", "disable=all\n")
	w.write(".editorconfig", "[*]\nshellcheck.disable=all\n")
	set := rules{severityKey: {level: wire.SeverityError, from: "warning"}, "SC2250": {level: wire.SeverityError}, "SC2068": {}}
	for _, sh := range shells(t) {
		out, err := w.lint(sh, set, "", "SHELLCHECK_OPTS=--exclude=SC2086")
		base := "ran opts=unset --norc --extended-analysis=full --enable=require-variable-braces "
		want := []string{base + "--severity=warning --exclude=SC2068 -- ./a.sh", base + "--severity=style --include=SC2250 -- ./a.sh"}
		for _, line := range want {
			if err != nil || !strings.Contains(out, line+"\n") {
				t.Errorf("%s: %v %q, want %q", sh, err, out, line)
			}
		}
	}
}

// TestADirectiveThatTurnsChecksOffIsRed: in every form shellcheck's parser takes.
func TestADirectiveThatTurnsChecksOffIsRed(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	texts := held(t, "texts.json")
	for _, c := range []struct {
		text string
		red  bool
	}{
		{"# shellcheck disable=SC2086\ntrue\n", true},
		{texts["a directive after a comment"], true},
		{"\\\n# shellcheck disable=SC2086\ntrue\n", true},
		{"\ufeff# shellcheck shell=sh disable='SC2086'\ntrue\n", true},
		{"true\n# shellcheck disable=all\ntrue\n", true},
		{"true\n# shellcheck shell=sh disable=all\ntrue\n", true},
		{"true\n# shellcheck disable=\"all\"\ntrue\n", true},
		{"true\n# shellcheck disable=SC1000,all\ntrue\n", true},
		{"true\n# shellcheck disable=2000-2100\ntrue\n", true},
		{"true\n# shellcheck disable=SC1 disable=SC2000-SC3000\ntrue\n", true},
		{"true\n{ # shellcheck disable=all\ntrue; }\n", true},
		{"true\n#\u00a0shellcheck\u00a0disable=all\ntrue\n", true},
		{"true\n# shellcheck source=./a#b disable=all\ntrue\n", true},
		{"true\n# shellcheck source-path=\"x #y\" disable=all\ntrue\n", true},
		{"true\necho '# shellcheck x'; # shellcheck disable=all\ntrue\n", true},
		{"# shellcheck source=./a#b disable=SC2086\ntrue\n", true},
		{"true\n# shellcheck disable=SC2086,2154\ntrue\n", false},
		{"true\n# shellcheck source=a-b.sh\ntrue\n", false},
		{"true\n# shellcheck disable=SC2086 # all of it - here\ntrue\n", false},
		{texts["a comment about a directive"], false},
	} {
		w.write("one", texts["sh"]+c.text)
		if strings.HasPrefix(c.text, "#!") || strings.HasPrefix(c.text, "\ufeff") {
			w.write("one", "true\n")
			w.write("two.sh", c.text)
		} else {
			w.write("two.sh", "true\n")
		}
		for _, sh := range shells(t) {
			out, err := w.lint(sh, warnings, "")
			if (err != nil) != c.red || strings.Contains(out, "turns ") != c.red {
				t.Errorf("%s %q: %v %q, want red %v", sh, c.text, err, out, c.red)
			}
		}
	}
}

// TestARunThatCouldNotJudgeIsRed, and a shell shellcheck does not read is said.
func TestARunThatCouldNotJudgeIsRed(t *testing.T) {
	red := func(t *testing.T, w *world, why string, env ...string) {
		t.Helper()
		for _, sh := range shells(t) {
			out, err := w.lint(sh, warnings, "", env...)
			if err == nil || !strings.Contains(out, why) {
				t.Errorf("%s: %v %q, want red with %q", sh, err, out, why)
			}
		}
	}
	texts := held(t, "texts.json")
	empty := newWorld(t)
	red(t, empty, "git tracks no file")

	old := newWorld(t)
	old.write("a.sh", "true\n")
	red(t, old, "takes shellcheck 0.12", "STUB_VERSION=0.11.0")

	unnamed := newWorld(t)
	unnamed.write("a.sh", "true\n")
	unnamed.write("b", texts["tcsh"])
	red(t, unnamed, "./b names the shell tcsh")

	broken := newWorld(t)
	broken.write("a.sh", "true\n")
	broken.tool("git", string(testdata(t, "git-that-lists-nothing")))
	red(t, broken, "git did not list", "REAL_GIT="+broken.git)

	shut := newWorld(t)
	shut.write("a.sh", "true\n")
	shut.write("b", texts["sh"])
	if err := os.Chmod(filepath.Join(shut.dir, "b"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(shut.dir, "b")); err != nil {
		red(t, shut, "./b was not read")
	}

	gone := newWorld(t)
	gone.write("a.sh", "true\n")
	gone.write("gone.sh", "true\n")
	remove(t, gone.dir, "gone.sh")
	red(t, gone, "./gone.sh was not read")

	closed := newWorld(t)
	closed.write("a.sh", "true\n")
	closed.write("shut/b", texts["sh"])
	folder := filepath.Join(closed.dir, "shut")
	if err := os.Chmod(folder, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) }) //nolint:gosec // a folder of the test's own
	if _, err := os.ReadDir(folder); err != nil {
		red(t, closed, "./shut/b was not read")
	}

	missing := newWorld(t)
	missing.write("a.sh", "true\n")
	remove(t, missing.bin, "shellcheck")
	only := []string{"PATH=" + missing.bin}
	for _, name := range []string{"git", "mktemp", "rm", "wc", "xargs", "awk", "sh"} {
		p, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		testkit.Link(t, p, filepath.Join(missing.bin, name))
	}
	red(t, missing, "shellcheck did not start", only...)

	passed := newWorld(t)
	passed.write("a.sh", "true\n")
	passed.write("z", texts["env zsh"])
	passed.write("z5", texts["zsh 5"])
	for _, sh := range shells(t) {
		out, err := passed.lint(sh, warnings, "")
		if err != nil || !strings.Contains(out, "./z is not judged: shellcheck reads no zsh") || !strings.Contains(out, "./z5 is not judged") {
			t.Errorf("%s: %v %q", sh, err, out)
		}
	}
}

// TestASubmoduleIsPassedOver: it is a tracked name that holds a folder, and no file of this repository.
func TestASubmoduleIsPassedOver(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	if err := os.Mkdir(filepath.Join(w.dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	w.run(w.git, "update-index", "--add", "--cacheinfo", "160000,1111111111111111111111111111111111111111,sub")
	for _, sh := range shells(t) {
		if out, err := w.lint(sh, warnings, ""); err != nil || strings.Contains(out, "sub") {
			t.Errorf("%s: %v %q", sh, err, out)
		}
	}
}

// TestACleanRunPrintsNothingExtra: what it says and what shellcheck says, and no error of the script's own.
func TestACleanRunPrintsNothingExtra(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	w.write("b", held(t, "texts.json")["sh true"])
	for _, sh := range shells(t) {
		out, err := w.lint(sh, warnings, "")
		for line := range strings.Lines(out) {
			if !strings.HasPrefix(line, "shellcheck 0.12.0: ") && !strings.HasPrefix(line, "ran ") {
				t.Errorf("%s: %v, the run also printed %q", sh, err, line)
			}
		}
	}
}

// TestAProjectWithNoShellFileIsGreen: the built script is a file that asks for the run, so a project whose only one it
// is has nothing to judge, and is told so.
func TestAProjectWithNoShellFileIsGreen(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"the built script alone": {".gragas/presets/shellcheck/run.sh": "BAD\n"},
		"no shell file":          {"a.txt": "text\n"},
		"a shell passed over":    {"b": held(t, "texts.json")["zsh"]},
	} {
		w := newWorld(t)
		for file, text := range files {
			w.write(file, text)
		}
		for _, sh := range shells(t) {
			out, err := w.lint(sh, warnings, "")
			if err != nil || !strings.Contains(out, "no shell file to judge") || strings.Contains(out, "ran ") {
				t.Errorf("%s, %s: %v %q", sh, name, err, out)
			}
		}
	}
}

// TestCodesAloneStillReadEveryScript: ShellCheck holds back its parser's messages too where codes are named, so a
// script it cannot read would be green with nothing judged.
func TestCodesAloneStillReadEveryScript(t *testing.T) {
	w := newWorld(t)
	w.write("a.sh", "true\n")
	codes := rules{"SC2086": {level: wire.SeverityError}, "SC1072": {level: wire.SeverityError}}
	for _, sh := range shells(t) {
		out, err := w.lint(sh, codes, "")
		if err != nil || !strings.Contains(out, "--include=SC1072,SC2086,SC1070,SC1071,SC1073,SC1088,SC1089 -- ./a.sh") {
			t.Errorf("%s: %v %q", sh, err, out)
		}
	}
}
