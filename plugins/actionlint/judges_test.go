package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// nothingToCheck is the tool's exit when it collects no file.
const nothingToCheck = 3

// TestJudgesAreWhatTheToolCollects holds wiring.judges to the pinned tool: one file alone in a repository, the run
// line with no file named, and the tool ends 3 exactly when no glob matches. Risk: a new pin collects one more kind
// of file, and gragas asks for no line of a tool that has something to judge. A new pin also takes a look at the
// tool's changelog, for a kind of file that no row names.
//
// Two differences are known and are not rows: the tool may collect a workflow that git ignores, and it finds the
// repository's workflows when it runs from a folder below the root. A file git ignores reaches no CI run, and gragas
// looks from the repository's root too.
func TestJudgesAreWhatTheToolCollects(t *testing.T) {
	mod, err := filepath.Abs("../../tools/actionlint.mod")
	if err != nil {
		t.Fatal(err)
	}
	// -n builds the pinned tool and prints where it is, so no case folder needs a module.
	build := exec.Command("go", "tool", "-modfile="+mod, "-n", "actionlint")
	build.Env = append(os.Environ(), "GOWORK=off") // go takes no -modfile in a workspace
	built, err := build.Output()
	if err != nil {
		t.Fatal(err)
	}
	tool := testkit.Program(strings.TrimSpace(string(built))).Env(os.Environ()...)
	globs, args := judges(t)
	for _, file := range []string{
		".github/workflows/a.yml",
		".github/workflows/a.yaml",
		".github/workflows/a.YML",
		".github/workflows/sub/a.yml",
		"workflows/a.yml",
		".github/a.yml",
		"sub/.github/workflows/a.yml",
		"action.yml",
		"action.yaml",
		".github/actions/x/action.yml",
		".hidden/action.yml",
		"node_modules/x/action.yml",
		"vendor/x/action.yaml",
		"Action.yml",
		"d/my-action.yml",
		".github/dependabot.yml",
		".github/dependabot.yaml",
		"dependabot.yml",
		"sub/.github/dependabot.yml",
	} {
		t.Run(file, func(t *testing.T) {
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command("git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
				t.Fatalf("git init: %v: %s", err, out)
			}
			write(t, dir, file, contentOf(file))
			r := tool.Dir(dir).Env("PWD=" + dir).Run(args...)
			if r.Code < 0 {
				t.Fatal(r.Stderr)
			}
			matched := false
			for _, g := range globs {
				matched = matched || matches(strings.Split(g, "/"), strings.Split(file, "/"))
			}
			if matched == (r.Code == nothingToCheck) {
				t.Errorf("a glob matches: %v, and the tool ends %d: %s%s", matched, r.Code, r.Out(), r.Stderr)
			}
		})
	}
}

// judges is the manifest's globs, and the words of its run line without the config it names.
func judges(t *testing.T) (globs, args []string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Wiring struct {
			Judges  []string `json:"judges"`
			RunLine string   `json:"run_line"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	words := strings.Fields(m.Wiring.RunLine)
	for i := 1; i < len(words); i++ {
		if words[i] == "--config" || words[i] == "-config-file" {
			i++
			continue
		}
		args = append(args, words[i])
	}
	return m.Wiring.Judges, args
}

// matches is gragas's glob grammar over the parts of a path: * and ? inside a name, ** for any number of folders.
func matches(glob, name []string) bool {
	if len(glob) == 0 {
		return len(name) == 0
	}
	if glob[0] == "**" {
		return matches(glob[1:], name) || len(name) > 0 && matches(glob, name[1:])
	}
	if len(name) == 0 {
		return false
	}
	ok, err := path.Match(glob[0], name[0])
	return err == nil && ok && matches(glob[1:], name[1:])
}

// contentOf is a file of the kind its name says, which the tool can read.
func contentOf(file string) string {
	switch {
	case strings.Contains(file, "dependabot"):
		return "version: 2\nupdates:\n  - package-ecosystem: gomod\n    directory: /\n    schedule:\n      interval: weekly\n"
	case strings.HasSuffix(strings.ToLower(file), "action.yml"), strings.HasSuffix(file, "action.yaml"):
		return "name: a\ndescription: a\nruns:\n  using: composite\n  steps:\n    - run: \"true\"\n      shell: bash\n"
	}
	return "on: push\npermissions: {}\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: \"true\"\n"
}

func write(t *testing.T, dir, file, text string) {
	t.Helper()
	at := filepath.Join(dir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
