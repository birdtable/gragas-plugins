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

// vetLine is held letter for letter. The space after -vettool matters: where the $( ) gives nothing, go takes ./...
// for the tool and fails, while "-vettool=" with nothing after it is go's own vet, green without the analyzers.
const vetLine = "go vet -vettool $(go tool -modfile=tools/go.mod -n go-analyzers) ./..."

// starts is each line's first word: a tool a package manager installs is named at its place in the project, and any
// other by its name alone.
var starts = map[string]string{
	"actionlint":    "actionlint",
	"agnix":         "agnix",
	"ast-grep":      "node_modules/.bin/ast-grep",
	"cspell":        "node_modules/.bin/cspell",
	"eslint":        "node_modules/.bin/eslint",
	"gitleaks":      "gitleaks",
	"golangci-lint": "golangci-lint",
	"go-vet":        "go",
	"html-validate": "node_modules/.bin/html-validate",
	"knip":          "node_modules/.bin/knip",
	"prettier":      "node_modules/.bin/prettier",
	"syncpack":      "node_modules/.bin/syncpack",
	"tsc":           "node_modules/.bin/tsc",
	"vale":          "vale",
	"zizmor":        "zizmor",
}

// noLine is the plugins with no run line, each with why.
var noLine = map[string]string{
	"claude-code":        "a harness, not a linter",
	"conftest":           "only the project knows its inputs",
	"dependency-cruiser": "only the project knows its source folders",
	"lychee":             "asks the network",
	"markdownlint":       "needs a glob, which the form cannot hold",
	"oasdiff":            "only the project knows the two specs",
	"osv-scanner":        "asks the network",
	"spectral":           "only the project knows its API files",
	"squawk":             "only the project knows its migrations",
	"stylelint":          "needs a glob, which the form cannot hold",
}

// plain is every word a line may hold beside its first and its setting: a new one is a decision made here.
var plain = []string{".", "git", "lint", "scan", "--check", "--noEmit", "--no-progress", "--offline", "--pre-commit", "--redact", "--staged"}

// required is the words a line is refused without.
var required = map[string][]string{
	"gitleaks": {"--redact"},  // else a hook writes the secret it found to the terminal
	"zizmor":   {"--offline"}, // else a token in the shell sends it to the network
}

type runLined struct {
	Tool    string `json:"tool"`
	Setting *struct {
		File string   `json:"file"`
		Argv []string `json:"argv"`
	} `json:"setting"`
	Wiring *struct {
		RunLine    string `json:"run_line"`
		RunLineAll string `json:"run_line_all"`
	} `json:"wiring"`
}

// judgeRunLineAll says what is wrong with the command over the whole tree, which CI runs: it stands beside a run
// line that reads staged changes alone, and is held to the same words.
func judgeRunLineAll(name string, m runLined) []string {
	if m.Wiring == nil || m.Wiring.RunLineAll == "" {
		return nil
	}
	line := m.Wiring.RunLineAll
	staged := strings.Split(m.Wiring.RunLine, " ")
	words := strings.Split(line, " ")
	switch {
	case !slices.Contains(staged, "--staged"):
		return []string{name + " has a run_line_all and no run_line with --staged"}
	case slices.Contains(words, "--staged") || slices.Contains(words, "--pre-commit"):
		return []string{name + ": run_line_all reads staged changes alone"}
	}
	return judgeWords(name, starts[name], m, line)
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
	case name == "go-vet":
		if line != vetLine {
			return []string{name + ": the line is not " + vetLine}
		}
		return nil
	}
	return judgeWords(name, start, m, line)
}

// judgeWords holds one line to its first word, its setting, the plain words and the words it needs.
func judgeWords(name, start string, m runLined, line string) []string {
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
		if !slices.Contains(plain, w) {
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
		for _, b := range append(judgeRunLine(name, m), judgeRunLineAll(name, m)...) {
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

func TestEachBadRunLineAllIsRefused(t *testing.T) {
	for _, c := range []struct{ line, all string }{
		{"gitleaks git --redact", "gitleaks git --redact"},
		{"gitleaks git --staged --redact", "gitleaks git --staged --redact"},
		{"gitleaks git --staged --redact", "gitleaks git"},
		{"gitleaks git --staged --redact", "gitleaks git --redact --log-opts=-1"},
	} {
		var m runLined
		text := `{"tool":"gitleaks","wiring":{"run_line":"` + c.line + `","run_line_all":"` + c.all + `"}}`
		if err := json.Unmarshal([]byte(text), &m); err != nil {
			t.Fatal(err)
		}
		if len(judgeRunLineAll("gitleaks", m)) == 0 {
			t.Errorf("%q beside %q passes", c.all, c.line)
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
		{"knip", knip, "node_modules/.bin/knip"},
		{"knip", knip, "node_modules/.bin/knip --config knip.json"},
		{"knip", knip, "node_modules/.bin/knip " + own + " " + own},
		{"gitleaks", "", "gitleaks git --staged"},
		{"zizmor", "", "zizmor ."},
		{"go-vet", "", "go vet ./..."},
		{"go-vet", "", "go vet -vettool=$(go tool -modfile=tools/go.mod -n go-analyzers) ./..."},
		{"go-vet", "", "go run example.com/x@latest ./..."},
		{"lychee", "", "lychee ."},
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
