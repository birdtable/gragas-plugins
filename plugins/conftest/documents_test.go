package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestTheScriptRefusesADocumentConftestWouldDrop runs the built script over one YAML file at a time: Conftest 0.71.1
// splits documents at a bare "---" line between two of the file's line ends alone, and says nothing of the rest.
func TestTheScriptRefusesADocumentConftestWouldDrop(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(stub, program), []byte("#!/bin/sh\necho conftest-ran\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		text string
		// line is the line the script names, 0 where Conftest runs.
		line int
	}{
		"bare separators":                   {"a: 1\n---\nb: 2\n", 0},
		"all in CRLF":                       {"a: 1\r\n---\r\nb: 2\r\n", 0},
		"a comment on the first line":       {"# c\n\n--- # note\nb: 2\n", 0},
		"an end line and no more":           {"a: 1\n...\n# c\n", 0},
		"an end line before a separator":    {"a: 1\n...\n---\nb: 2\n", 0},
		"indented in a block":               {"a: |\n  --- x\n  ...\nb: 2\n", 0},
		"no last line end, CRLF":            {"a: 1\r\nb: 2", 0},
		"a comment on a separator":          {"a: 1\n--- # note\nb: 2\n", 2},
		"a space after it":                  {"a: 1\n--- \nb: 2\n", 2},
		"a tab after it":                    {"a: 1\n---\t\nb: 2\n", 2},
		"text after it":                     {"a: 1\n--- |\n  b\n", 2},
		"after an empty first document":     {"---\n--- # note\nb: 2\n", 2},
		"CRLF, then LF":                     {"a: 1\r\nc: 3\n---\nb: 2\n", 2},
		"LF, then CRLF":                     {"a: 1\n---\nb: 2\r\n", 3},
		"a CR alone":                        {"a: 1\r---\rb: 2\n", 1},
		"an end line between two documents": {"a: 1\n...\nb: 2\n", 3},
		"CRLF, the last line in LF":         {"a: 1\r\nb: 2\n", 2},
		"a Unicode line end":                {"a: 1\u2028---\u2028b: 2\n", 1},
		"UTF-16":                            {"\xff\xfea\x00", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
				"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
			for file, text := range map[string]string{
				// e.yml is read first, and nothing of it counts for f.yml.
				"e.yml":     "a: 1\r\n---\r\nb: 2\r\n",
				"f.yml":     c.text,
				builtScript: script("made by us", []scripted{{name: "a", patterns: []string{"*.yml"}}}),
			} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"init", "--quiet"}, {"-c", "core.autocrlf=false", "add", "e.yml", "f.yml"}} {
				cmd := exec.Command(git, args...)
				cmd.Dir, cmd.Env = dir, env
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %q: %v\n%s", args, err, out)
				}
			}
			cmd := exec.Command(sh, builtScript)
			cmd.Dir, cmd.Env = dir, env
			out, err := cmd.CombinedOutput()
			ran := strings.Contains(string(out), "conftest-ran")
			if c.line == 0 {
				if err != nil || !ran {
					t.Errorf("%v, %q, want a run", err, out)
				}
				return
			}
			want := "conftest: ./f.yml:" + strconv.Itoa(c.line) + ": "
			if err == nil || ran || !strings.Contains(string(out), want) {
				t.Errorf("%v, %q, want %q and no run", err, out, want)
			}
		})
	}
}
