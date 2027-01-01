package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheScriptHoldsAReport runs the built script over a repository, with a stand-in for Conftest that prints what it
// was handed after the project's files.
func TestTheScriptHoldsAReport(t *testing.T) {
	t.Parallel()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	for name, text := range map[string]string{
		program: "#!/bin/sh\nwhile [ \"$1\" != -- ]; do shift; done\nshift 2\nfor n; do echo \"<${n##*/}>\"; cat \"$n\"; done\nexit 3\n",
		"git":   "#!/bin/sh\ncase \"$*\" in *\"$GIT_FAILS\"*) exit 128 ;; esac\nexec '" + filepath.ToSlash(git) + "' \"$@\"\n",
	} {
		if err := os.WriteFile(filepath.Join(stub, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const node = "<?xml version=\"1.0\"?>\n<testsuites>\n</testsuites>\n\n"
	past, now := time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour)
	write := func(t *testing.T, dir, name, text string, at time.Time) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(full, at, at); err != nil {
			t.Fatal(err)
		}
	}
	type project struct {
		t   *testing.T
		dir string
		git func(args ...string)
	}
	for name, c := range map[string]struct {
		report   string
		today    bool
		files    map[string]string // written beside package.json, an hour old
		change   func(p project)
		gitFails string
		why      string
		says     []string
	}{
		"go": {report: "go", files: map[string]string{"reports/go.json": "{\"a\":1}\n{\"b\":2}\n"},
			says: []string{"<report-go.json>\n[\n{\"a\":1}\n,\n{\"b\":2}\n]"}},
		"node":     {report: "node", files: map[string]string{"reports/node.xml": node}, says: []string{"<report-node.xml>", "</testsuites>"}},
		"node cut": {report: "node", files: map[string]string{"reports/node.xml": "<testsuites>\n</testsuites>\n<more"}, why: "is cut off"},
		"dependency-cruiser": {report: "dependency-cruiser", files: map[string]string{"reports/dependency-cruiser.json": "{}\n"},
			says: []string{"<report-dependency-cruiser.json>"}},
		"agnix":            {report: "agnix", files: map[string]string{"reports/agnix.json": "{}\n"}, says: []string{"<report-agnix.json>"}},
		"vitest and today": {report: "vitest", today: true, files: map[string]string{"reports/vitest.json": "{}\n"}, says: []string{"<report-vitest.json>", "<today.json>\n{\"today\":\""}},
		"today alone":      {today: true, says: []string{"<today.json>"}},
		"absent":           {report: "go", why: "reports is no folder"},
		"another's alone":  {report: "go", files: map[string]string{"reports/vitest.json": "{}"}, why: "is not there"},
		"empty":            {report: "lychee", files: map[string]string{"reports/lychee.json": ""}, why: "is not there"},
		"in git":           {report: "go", files: map[string]string{"reports/go.json": "{}"}, change: func(p project) { p.git("add", "reports/go.json") }, why: "is in git"},
		"in git in another case": {report: "go", files: map[string]string{"reports/go.json": "{}"}, change: func(p project) {
			p.git("update-index", "--add", "--cacheinfo", "100644,e69de29bb2d1d6434b8b29ae775ad8c2e48c5391,reports/Go.json")
		}, why: "is in git"},
		"git cannot say":    {report: "go", files: map[string]string{"reports/go.json": "{}"}, gitFails: "error-unmatch", why: "git could not say"},
		"git lists nothing": {report: "go", files: map[string]string{"reports/go.json": "{}"}, gitFails: "ls-files -z", why: "did not list the files"},
		"the folder is a link": {report: "go", files: map[string]string{"old/go.json": "{}"}, change: func(p project) {
			p.git("add", "old/go.json")
			if err := os.Symlink("old", filepath.Join(p.dir, "reports")); err != nil {
				p.t.Skip(err)
			}
		}, why: "reports is no folder"},
		"the folder has its own git": {report: "go", files: map[string]string{"reports/go.json": "{}", "reports/.git/HEAD": "x"}, why: "reports is no folder"},
		"the report is a link": {report: "go", files: map[string]string{"reports/real.json": "{}"}, change: func(p project) {
			if err := os.Symlink("real.json", filepath.Join(p.dir, "reports/go.json")); err != nil {
				p.t.Skip(err)
			}
		}, why: "is not there"},
		"older than a tracked file": {report: "go", files: map[string]string{"reports/go.json": "{}"}, change: func(p project) {
			write(p.t, p.dir, "package.json", "{}\n", time.Now().Add(-time.Minute))
		}, why: "is older than ./package.json"},
		"older than a new file": {report: "go", files: map[string]string{"reports/go.json": "{}"}, change: func(p project) {
			write(p.t, p.dir, "-new test.js", "x", time.Now().Add(-time.Minute))
		}, why: "is older than ./-new test.js"},
		"newer ignored files and reports": {report: "go", files: map[string]string{"reports/go.json": "{}", ".gitignore": "out\n"}, change: func(p project) {
			write(p.t, p.dir, "out", "x", time.Now().Add(-time.Minute))
			write(p.t, p.dir, "reports/lychee.json", "x", time.Now().Add(-time.Minute))
		}, says: []string{"<report-go.json>"}},
		"dated later than now": {report: "go", files: map[string]string{"reports/go.json": "{}"}, change: func(p project) {
			write(p.t, p.dir, "reports/go.json", "{}", time.Now().Add(time.Hour))
		}, why: "is dated later than now"},
		"a tracked file is gone": {report: "go", files: map[string]string{"reports/go.json": "{}", "a.js": "x"}, change: func(p project) {
			p.git("add", "a.js")
			if err := os.Remove(filepath.Join(p.dir, "a.js")); err != nil {
				p.t.Fatal(err)
			}
		}, why: "cannot be held against every file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			fails := c.gitFails
			if fails == "" {
				fails = "no such words"
			}
			env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_FAILS="+fails,
				"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
			in := func(args ...string) {
				cmd := exec.Command(git, args...)
				cmd.Dir, cmd.Env = dir, env
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %q: %v\n%s", args, err, out)
				}
			}
			write(t, dir, "package.json", "{}\n", past)
			// The script stands outside the project, so it is none of the files a report is held against.
			built := filepath.Join(t.TempDir(), builtScript)
			write(t, filepath.Dir(built), builtScript, script("made by us", []scripted{{name: "a", patterns: []string{"package.json"}, report: c.report, today: c.today}}), past)
			in("init", "--quiet")
			in("add", "package.json")
			for file, text := range c.files {
				write(t, dir, file, text, now)
			}
			if c.change != nil {
				c.change(project{t, dir, in})
			}
			before := time.Now().UTC().Format(time.DateOnly)
			cmd := exec.Command(sh, built)
			cmd.Dir, cmd.Env = dir, env
			out, _ := cmd.CombinedOutput()
			said, code := strings.ReplaceAll(string(out), "\r", ""), cmd.ProcessState.ExitCode()
			ran := strings.Contains(said, "<report-") || strings.Contains(said, "<today.json>")
			want := 3
			if c.why != "" {
				want = 1
			}
			if code != want || !strings.Contains(said, c.why) || ran != (c.why == "") {
				t.Fatalf("%s: ended %d, want %d and %q:\n%s", runtime.GOOS, code, want, c.why, said)
			}
			for _, w := range c.says {
				if !strings.Contains(said, w) {
					t.Errorf("no %q in:\n%s", w, said)
				}
			}
			if after := time.Now().UTC().Format(time.DateOnly); c.today && !strings.Contains(said, before) && !strings.Contains(said, after) {
				t.Errorf("not today: %s", said)
			}
		})
	}
}

// Each option holds its fixed words alone, and the script makes what a built policy asks for.
func TestBuildTakesTheReportAndTodayOptions(t *testing.T) {
	const rego = "package gragas.runs\n\ndeny contains msg if {\n\tmsg := \"x\"\n}\n"
	entry := func(options map[string]any) wire.BuildEntry {
		options["rego"] = rego
		e := ruled("runs", options, "r")
		e.Files = []string{"**/package.json"}
		return e
	}
	res, err := buildOf(wire.BuildRequest{}, entry(map[string]any{"report": "node", "today": true}))
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(res.Files, func(f wire.BuiltFile) bool { return f.Path == builtScript })
	if at < 0 || !strings.Contains(res.Files[at].Text, ` "$lists/report-node.xml" "$lists/today.json"`) {
		t.Errorf("the built files: %+v", res.Files)
	}
	for _, bad := range []map[string]any{{"report": "jest"}, {"report": "reports/go.json"}, {"today": "2027-01-01"}} {
		_, err = buildOf(wire.BuildRequest{}, entry(bad))
		if e, ok := err.(*wire.Error); !ok || !strings.HasSuffix(e.Path, "/options") {
			t.Errorf("%v: %v", bad, err)
		}
	}
}

// Each example policy under testdata/reports, which a rulebook takes word for word, is one build accepts.
func TestBuildTakesTheReportPolicies(t *testing.T) {
	files, err := filepath.Glob("testdata/reports/*.rego")
	if err != nil || len(files) != 8 {
		t.Fatalf("%d policies: %v", len(files), err)
	}
	for _, f := range files {
		text, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(f), ".rego")
		e := ruled(name, map[string]any{"rego": string(text)}, "r")
		e.Files = []string{"**/package.json"}
		if _, err := buildOf(wire.BuildRequest{}, e); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
