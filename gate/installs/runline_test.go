package installs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A run line is pasted into a hook and runs at every commit, and gragas's schema holds its characters only. These
// hold the rest, over every plugin: it starts the installed tool and fetches nothing, writes nothing, names no
// config but the plugin's own setting, and weakens nothing.

const presets = ".gragas/presets/"

// vetLine is held letter for letter: the analyzers' own command, which fails where the project has no tool line for
// it, given the placed file, which says the analyzers that run and their flags.
const vetLine = "go tool -modfile=tools/go.mod go-analyzers --config .gragas/presets/go/go-analyzers.json ./..."

// shellcheckLine is held letter for letter: it starts the script the plugin's build writes, which gragas's lock holds.
const shellcheckLine = "sh .gragas/presets/shellcheck/run.sh"

// conftestLine is held letter for letter: it starts the script the plugin's build writes, which gragas's lock holds.
const conftestLine = "sh .gragas/presets/conftest/run.sh"

// starts is each line's first word: a tool a package manager installs is named at its place in the project, and any
// other by its name alone.
var starts = map[string]string{
	"actionlint":    "actionlint",
	"agnix":         "agnix",
	"ast-grep":      "node_modules/.bin/ast-grep",
	"conftest":      "sh",
	"biome":         "node",
	"cspell":        "node_modules/.bin/cspell",
	"eslint":        "node_modules/.bin/eslint",
	"gitleaks":      "gitleaks",
	"go":            "go",
	"golangci-lint": "golangci-lint",
	"html-validate": "node_modules/.bin/html-validate",
	"jscpd":         "node_modules/.bin/jscpd",
	"knip":          "node",
	"prettier":      "node",
	// Its run is the script build writes, which node runs.
	"publint": "node",
	// Its checkers are a script of the installed package, which node runs.
	"rulebook-checks": "node",
	"shellcheck":      "sh",
	"syncpack":        "node_modules/.bin/syncpack",
	"tsc":             "node_modules/.bin/tsc",
	"vale":            "vale",
	"zizmor":          "zizmor",
}

// noLine is the plugins with no run line, each with why.
var noLine = map[string]string{
	"changie":            "a person runs it to write an entry, no hook does",
	"claude-code":        "a harness, not a linter",
	"claude-review":      "a harness, not a linter",
	"commitlint":         "it reads a commit message, not the tree",
	"dependency-cruiser": "only the project knows its source folders",
	"goreleaser":         "nothing runs it before a release",
	"lychee":             "asks the network",
	"markdownlint-cli2":  "needs a glob, which the form cannot hold",
	"oasdiff":            "only the project knows the two specs",
	"osv-scanner":        "asks the network",
	"spectral":           "only the project knows its API files",
	"squawk":             "only the project knows its migrations",
	"stylelint":          "needs a glob, which the form cannot hold",
	"vitest":             "its config is read, and no run of it is judged",
}

// plain is every word a line may hold beside its first and its setting: a new one is a decision made here.
var plain = []string{".", "git", "lint", "scan", "--check", "--noEmit", "--no-progress", "--offline", "--pre-commit", "--redact", "--staged",
	"--strict-collection", // zizmor: a file it cannot read fails the run, and is not left out
	"-shellcheck=",        // actionlint: starts no shellcheck it finds on the PATH
	"-pyflakes=",          // actionlint: starts no pyflakes it finds on the PATH
	"node_modules/{build}/checkers/rulebook-checks/run.mjs", // rulebook-checks: the checkers of the installed package
	"--table", "{table}", // rulebook-checks: the digest of the release's table of checks
	"--exit-code=1", // jscpd: a clone fails the run, where jscpd by itself exits 0
}

// its is the words one plugin's line alone may hold.
var its = map[string][]string{
	"ast-grep": {"--no-ignore", "hidden"}, // reads the hidden folders it skips by itself
	// prettier: the script build writes, whose words a test of the plugin holds
	"prettier": {".gragas/presets/prettier/run.mjs"},
	// biome: the script build writes, as prettier's
	"biome": {".gragas/presets/biome/run.mjs"},
	// knip: the script build writes, as prettier's
	"knip": {".gragas/presets/knip/run.mjs"},
}

// required is the words a line is refused without.
var required = map[string][]string{
	"rulebook-checks": {"--table", "{table}"},               // without it the runner takes any table
	"ast-grep":        {"--no-ignore", "hidden"},            // else a rule over .github is never read
	"prettier":        {".gragas/presets/prettier/run.mjs"}, // else the ignore file and the variables are not set
	"knip":            {".gragas/presets/knip/run.mjs"},     // CI runs this script, and no other line counts
	"biome":           {".gragas/presets/biome/run.mjs"},    // CI runs this script, and no other line counts
	"gitleaks":        {"--redact"},                         // else a hook writes the secret it found to the terminal
	"jscpd":           {"--exit-code=1"},                    // else a hook passes over every clone
	"zizmor":          {"--offline"},                        // else a token in the shell sends it to the network
}

type runLined struct {
	Tool    string `json:"tool"`
	Setting *struct {
		File string   `json:"file"`
		Argv []string `json:"argv"`
	} `json:"setting"`
	Wiring *struct {
		RunLine string `json:"run_line"`
	} `json:"wiring"`
}

// judgeRunLine says what is wrong with the run line of the plugin name.
func judgeRunLine(name string, m runLined) []string {
	line := ""
	if m.Wiring != nil {
		line = m.Wiring.RunLine
	}
	start, known := starts[name]
	switch {
	case line == "" && noLine[name] != "":
		return nil
	case line == "":
		return []string{name + " has no run_line and no reason in noLine"}
	case !known || noLine[name] != "":
		return []string{name + " has a run_line, and it is not in starts or is in noLine too"}
	case name == "go":
		if line != vetLine {
			return []string{name + ": the line is not " + vetLine}
		}
		return nil
	case name == "shellcheck":
		if line != shellcheckLine {
			return []string{name + ": the line is not " + shellcheckLine}
		}
		return nil
	case name == "conftest":
		if line != conftestLine {
			return []string{name + ": the line is not " + conftestLine}
		}
		return nil
	}
	words := strings.Split(line, " ")
	if words[0] != start {
		return []string{name + ": the line starts " + words[0] + ", not " + start}
	}
	rest := words[1:]
	var bad []string
	if m.Setting != nil && m.Setting.Argv != nil {
		var want []string
		for _, w := range m.Setting.Argv {
			want = append(want, strings.ReplaceAll(w, "{file}", presets+m.Tool+"/"+m.Setting.File))
		}
		at := -1
		for i := 0; i+len(want) <= len(rest); i++ {
			if slices.Equal(rest[i:i+len(want)], want) {
				at = i
				break
			}
		}
		if at < 0 {
			bad = append(bad, name+": the line does not hold its setting, "+strings.Join(want, " "))
		} else {
			rest = slices.Delete(slices.Clone(rest), at, at+len(want))
		}
	}
	for _, w := range rest {
		if !slices.Contains(plain, w) && !slices.Contains(its[name], w) {
			bad = append(bad, name+": the word "+w+" is not in the list a run line may hold")
		}
	}
	for _, w := range required[name] {
		if !slices.Contains(words, w) {
			bad = append(bad, name+": the line has no "+w)
		}
	}
	return bad
}

func TestRunLines(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(root, "plugins", "*", "*", "plugin.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no plugin.json read: %v", err)
	}
	seen := map[string]bool{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m runLined
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		name := filepath.Base(filepath.Dir(filepath.Dir(f)))
		seen[name] = true
		for _, b := range judgeRunLine(name, m) {
			t.Error(b)
		}
	}
	for name := range starts {
		if !seen[name] {
			t.Errorf("starts names %s, which has no plugin.json", name)
		}
	}
	for name := range noLine {
		if !seen[name] {
			t.Errorf("noLine names %s, which has no plugin.json", name)
		}
	}
}

func TestEachBadRunLineIsRefused(t *testing.T) {
	const knip = `"setting":{"file":"c.json","argv":["--config","{file}"]},`
	const own = "--config .gragas/presets/knip/c.json"
	for _, c := range []struct{ name, setting, line string }{
		{"eslint", "", "npx eslint ."},
		{"eslint", "", "pnpm exec eslint ."},
		{"eslint", "", "node_modules/.bin/eslint . --fix"},
		{"eslint", "", "node_modules/.bin/eslint . --quiet"},
		{"eslint", "", "node_modules/.bin/eslint --config other.js ."},
		{"eslint", "", "node_modules/.bin/eslint ../other"},
		{"eslint", "", "CI=1 node_modules/.bin/eslint ."},
		{"knip", knip, "node .gragas/presets/knip/run.mjs"},
		{"knip", knip, "node .gragas/presets/knip/run.mjs --config knip.json"},
		{"knip", knip, "node .gragas/presets/knip/run.mjs " + own + " " + own},
		{"gitleaks", "", "gitleaks git --staged"},
		{"jscpd", "", "node_modules/.bin/jscpd ."},
		{"zizmor", "", "zizmor ."},
		{"shellcheck", "", "shellcheck run.sh"},
		{"go", "", "go vet ./..."},
		{"go", "", "go vet -vettool $(go tool -modfile=tools/go.mod -n go-analyzers) ./..."},
		{"go", "", "go tool -modfile=tools/go.mod go-analyzers ./..."},
		{"go", "", "go run example.com/x@latest ./..."},
		{"lychee", "", "lychee ."},
		{"ast-grep", "", "node_modules/.bin/ast-grep scan"},
		{"conftest", "", "sh run.sh"},
		{"conftest", "", "conftest test ."},
		{"publint", "", "npx publint"},
		{"eslint", "", "node_modules/.bin/eslint . --no-ignore"},
		{"a-new-plugin", "", ""},
	} {
		var m runLined
		text := `{"tool":"` + c.name + `",` + c.setting + `"wiring":{"run_line":"` + c.line + `"}}`
		if err := json.Unmarshal([]byte(text), &m); err != nil {
			t.Fatal(err)
		}
		if len(judgeRunLine(c.name, m)) == 0 {
			t.Errorf("%s: %q passes", c.name, c.line)
		}
	}
}
