// Package configs_test holds what `gragas check`, at the pin of gate/pins.conf
// and with a settings file of the run's own, does with an ordinary config of each tool the
// tree has a plugin for: it reads it, or refuses it naming the setting that
// turns the sandbox on, or says it holds no reader for the tool. The bundles are
// the tree's own.
//
// It builds gragas and installs a real tool, so go-tests leaves it out (the
// folder's leading underscore) and the Taskfile's plugins-configs runs it.
package configs_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/confine"
)

// onWindows says whether the tests run on Windows: the folder asks for the system in one place.
const onWindows = runtime.GOOS == "windows"

const root = "../../.."

// outcome is what check does with a tool's config.
type outcome int

const (
	// read: the rule the config meets is no finding, the one it misses is one.
	read outcome = iota
	// refused: the rules are not checked, and the reason names the setting.
	refused
	// noReader: check has no reader of the tool, whatever its config says.
	noReader
	// noRelease: check reads the tool from a file of the release, and the small book's holds none.
	noRelease
	// notReady: the tool is not on this machine, so check reads nothing of it.
	notReady
	// noBlock: this system has no network block, so check reads no config that needs one.
	noBlock
)

// reasons is what the not-checked row of an outcome says.
var reasons = map[outcome]string{
	refused:   "the sandbox setting is not netblock",
	noReader:  "no reader is held for this tool",
	noRelease: "the release holds no file",
	notReady:  "is not ready on this machine",
	noBlock:   "this system gives no network block",
}

type project struct {
	name string
	// plugin is the folder under plugins/. The tool the rules bind and check
	// names is the one its manifest names, which need not be the same.
	plugin string
	want   outcome
	files  map[string]string
	// met is a key the config meets and missed one it does not.
	met, missed string
	// after are files added once the project's release is pinned, from the repository's root.
	after map[string]string
	// folder is the folder of the repository the project lies in, "" for its root. Such a project keeps the placed
	// file, so that check can end on 0.
	folder string
	// bound are the entries of the small book, for a plugin that builds no preset of a made-up key. Without them the
	// book binds met and missed.
	bound []binding
	// compared is a tool whose plugin compares the project's own files with the placed one, so a finding for missed
	// stands before that file is taken away too.
	compared bool
	// sandboxed is a tool whose config gragas reads only behind the network block: the config loads code, or its
	// file is no JSON or YAML. go is one too: check reads its entries by running the tool behind the block.
	sandboxed bool
	// noTool is a case on a system where no tool is named to it: the project as init left it has the row that says
	// the tool is not ready.
	noTool bool
	// noModule leaves the go.mod out of the project, which every other case has.
	noModule bool
	// glob are the files the small book's rules hold in, "" for Go files.
	glob string
	// ownLines is a case that writes the project's own lines itself, after init: its project keeps the placed files.
	ownLines bool
	// initAt is how init is answered where a case answers it, given init's words with the release's hash; nil runs it
	// with --apply.
	initAt func(words []string)
	// kept hands a case the project check read, its environment and gragas, to change it and check again.
	kept func(dir string, env []string, bin string)
}

// on is the row as it stands on a system. Windows has no network block, and gragas says so of a sandboxed config
// before it looks for the tool, whatever the setting.
func (p project) on(goos string) project {
	if p.sandboxed && goos == "windows" {
		p.want = noBlock
	}
	return p
}

// binding is an entry of the small book: its key, and its value and options as JSON.
type binding struct {
	key, value, options string
	// noFiles is a rule that names no files, so it holds in every file; any other takes the project's glob.
	noFiles bool
	// scoped is a rule whose scope is the glob, as a path tag of the book's tables: a release's build hands the plugin
	// those paths as the entry's files.
	scoped bool
}

func golangci(name, file, text string, want outcome) project {
	return project{
		name: name, plugin: "golangci-lint", want: want,
		files: map[string]string{file: text},
		met:   "misspell", missed: "dupl",
	}
}

var projects = []project{
	golangci("golangci-lint yml", ".golangci.yml", "version: \"2\"\nlinters:\n  enable: [misspell]\n", read),
	golangci("golangci-lint yaml", ".golangci.yaml", "version: \"2\"\nlinters:\n  enable: [misspell]\n", read),
	golangci("golangci-lint json", ".golangci.json", `{"version":"2","linters":{"enable":["misspell"]}}`+"\n", read),
	golangci("golangci-lint toml", ".golangci.toml", "version = \"2\"\n[linters]\nenable = [\"misspell\"]\n", refused),
	{
		name: "tsc", plugin: "tsc", want: refused, met: "strict", missed: "noImplicitAny",
		files: map[string]string{
			"tsconfig.json":      `{"compilerOptions":{"strict":true}}` + "\n",
			"node_modules/.keep": "",
			"index.ts":           "export const one = 1;\n",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "eslint", plugin: "eslint", want: refused, met: "eqeqeq", missed: "curly",
		files: map[string]string{
			"eslint.config.js":   "export default [{ rules: { eqeqeq: \"error\" } }];\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true,"type":"module"}` + "\n",
		},
	},
	{
		// gitleaks is compared by its plugin, so a finding names the rule: the first rule binds github-pat, the second
		// private-key, which the config switches off.
		name: "gitleaks", plugin: "gitleaks", sandboxed: true, want: read, met: "go.errors.1", missed: "go.errors.2",
		bound:    []binding{{key: "github-pat"}, {key: "private-key"}},
		compared: true,
		files:    map[string]string{".gitleaks.toml": "[extend]\nuseDefault = true\ndisabledRules = [\"private-key\"]\n"},
	},
	{
		name: "ast-grep", plugin: "ast-grep", want: notReady, met: "one", missed: "two",
		files: map[string]string{"sgconfig.yml": "ruleDirs: [rules]\n"},
	},
	{
		name: "conftest", plugin: "conftest", want: refused, met: "one", missed: "two", glob: "**/*.yml",
		bound: []binding{
			{key: "one", scoped: true, options: `{"rego":"package gragas.one\n\nimport rego.v1\n\ndeny contains msg if {\n\tinput.one\n\tmsg := \"one\"\n}\n"}`},
			{key: "two", scoped: true, options: `{"rego":"package gragas.two\n\nimport rego.v1\n\ndeny contains msg if {\n\tinput.two\n\tmsg := \"two\"\n}\n"}`},
		},
		files: map[string]string{"conftest.toml": "policy = \"policy\"\n"},
	},
	{
		name: "dependency-cruiser", plugin: "dependency-cruiser", want: refused, bound: []binding{{key: "no-circular", value: `{"circular": true}`, options: `{"path": "^src"}`}},
		met: "one", missed: "two",
		files: map[string]string{
			".dependency-cruiser.json": `{"forbidden":[]}` + "\n",
			"node_modules/.keep":       "",
			"package.json":             `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "go", plugin: "go", sandboxed: true, want: notReady, met: "one", missed: "two",
	},
	{
		name: "markdownlint-cli2", plugin: "markdownlint-cli2", want: refused, met: "MD013", missed: "MD047",
		files: map[string]string{".markdownlint-cli2.jsonc": `{"config":{"MD013":false}}` + "\n"},
	},
	{
		name: "cspell", plugin: "cspell", want: refused, bound: []binding{{key: "language", value: `"en"`}},
		met: "one", missed: "two",
		files: map[string]string{
			"cspell.json":        `{"version":"0.2","language":"en"}` + "\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "html-validate", plugin: "html-validate", want: refused, met: "no-inline-style", missed: "void-style",
		files: map[string]string{".htmlvalidate.json": `{"rules":{}}` + "\n"},
	},
	{
		name: "lychee", plugin: "lychee", sandboxed: true, want: notReady, bound: []binding{{key: "offline", value: "true"}},
		met: "one", missed: "two",
		files: map[string]string{"lychee.toml": "offline = true\n"},
	},
	{
		name: "vale", plugin: "vale", sandboxed: true, want: notReady, bound: []binding{{key: "Vale.Repetition"}, {key: "Vale.Spelling"}},
		met: "one", missed: "two",
		files: map[string]string{".vale.ini": "StylesPath = styles\n\n[*.md]\nBasedOnStyles = Vale\n"},
	},
	{
		name: "agnix", plugin: "agnix", want: refused, met: "AS-001", missed: "AS-002",
		files: map[string]string{".agnix.toml": "severity = \"Warning\"\n"},
	},
	{
		name: "zizmor", plugin: "zizmor", want: notReady, met: "template-injection", missed: "artipacked",
		files: map[string]string{"zizmor.yml": "rules: {}\n"},
	},
	{
		name: "actionlint", plugin: "actionlint", want: notReady, met: "syntax-check", missed: "expression",
		files: map[string]string{".github/actionlint.yaml": "self-hosted-runner:\n  labels: []\n"},
	},
	{
		name: "osv-scanner", plugin: "osv-scanner", want: noReader, met: "one", missed: "two",
		files: map[string]string{"osv-scanner.toml": "IgnoredVulns = []\n"},
	},
	{
		name: "spectral", plugin: "spectral", want: refused, bound: []binding{{key: "operation-description"}, {key: "info-contact"}},
		met: "one", missed: "two",
		files: map[string]string{
			".spectral.yaml":     "extends: spectral:oas\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "squawk", plugin: "squawk", want: refused, bound: []binding{{key: "require-lock-timeout"}, {key: "require-statement-timeout"}},
		met: "one", missed: "two",
		files: map[string]string{
			".squawk.toml":       "excluded_rules = []\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "syncpack", plugin: "syncpack", want: refused, met: "DiffersToLocal", missed: "DiffersToPin",
		files: map[string]string{".syncpackrc.json": `{"versionGroups":[]}` + "\n"},
	},
	{
		name: "oasdiff", plugin: "oasdiff", sandboxed: true, want: notReady, bound: []binding{{key: "response-optional-property-removed"}, {key: "api-path-removed-without-deprecation"}},
		met: "one", missed: "two",
		files: map[string]string{"oasdiff-severity-levels.txt": "api-removed-without-deprecation err\n"},
	},
	{
		name: "prettier", plugin: "prettier", want: refused, bound: []binding{{key: "format"}}, met: "format", missed: "format",
		files: map[string]string{
			".prettierrc":        "semi: true\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "stylelint", plugin: "stylelint", want: refused, met: "color-no-hex", missed: "block-no-empty",
		files: map[string]string{".stylelintrc.json": `{"rules":{}}` + "\n"},
	},
	{
		name: "commitlint", plugin: "commitlint", want: refused, met: "body-empty", missed: "body-empty",
		bound: []binding{{key: "body-empty", value: `["never"]`}},
		files: map[string]string{"commitlint.config.js": "export default {};\n"},
	},
	{
		name: "jscpd", plugin: "jscpd", want: refused, met: "jscpd/duplicate-code", missed: "jscpd/duplicate-code",
		bound: []binding{{key: "jscpd/duplicate-code", options: `{"minLines": 5, "minTokens": 50}`}},
		files: map[string]string{
			".jscpd.json":        "{}\n",
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "rulebook-checks", plugin: "rulebook-checks", want: refused, met: "gate-steps/module-sums", missed: "name-lists/write-list",
		files: map[string]string{
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "knip", plugin: "knip", want: refused, met: "dependencies", missed: "files",
		files: map[string]string{"knip.json": `{"entry":["index.js"]}` + "\n"},
	},
	{
		// Biome's config is compared by its plugin, so a finding names the rule: the first rule binds the complexity
		// rule at 20, which the project's file keeps, the second noDebugger, which it switches off. gragas asks the
		// tool its version first, so Biome is installed and named to it; on Windows none is named.
		name: "biome", plugin: "biome", want: biomeWant(), noTool: onWindows, compared: true, glob: "**/*.ts",
		met: "go.errors.1", missed: "go.errors.2", bound: biomeBound,
		files: map[string]string{
			"biome.json":   `{"linter":{"rules":{"complexity":{"noExcessiveCognitiveComplexity":{"level":"error","options":{"maxAllowedComplexity":20}}},"suspicious":{"noDebugger":"off"}}}}}` + "\n",
			"package.json": `{"name":"example","private":true}` + "\n",
			"src/a.ts":     "export const one = 1;\n",
		},
	},
	{
		// publint reads no config of its own: what is read is the release's script, which loads the package.
		name: "publint", plugin: "publint", want: refused, met: "targets", missed: "USE_LICENSE",
		files: map[string]string{
			"node_modules/.keep": "",
			"package.json":       `{"name":"example","private":true}` + "\n",
		},
	},
	{
		name: "shellcheck", plugin: "shellcheck", want: refused, met: "SC2086", missed: "SC2154",
		files: map[string]string{".shellcheckrc": "shell=sh\n", "run.sh": "printf '%s\\n' \"$1\"\n"},
	},
}

// TestEveryPluginHasAProject: a plugin added to the tree without a project here
// is red. Risk: a new tool whose ordinary config nobody reads.
func TestEveryPluginHasAProject(t *testing.T) {
	manifests, err := filepath.Glob(filepath.Join(root, "plugins", "*", "*", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tree, held []string
	for _, m := range manifests {
		tree = append(tree, filepath.Base(filepath.Dir(filepath.Dir(m))))
	}
	for _, p := range projects {
		held = append(held, p.plugin)
	}
	for _, c := range referenced {
		held = append(held, c.plugin)
	}
	// A harness takes no tool's config, so it has no project here.
	for _, m := range manifests {
		data, err := os.ReadFile(m)
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			Kind string `json:"kind"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		if manifest.Kind != "harness" {
			continue
		}
		harness := filepath.Base(filepath.Dir(filepath.Dir(m)))
		if slices.Contains(held, harness) {
			t.Errorf("%s is a harness, and has a project here", harness)
		}
		tree = slices.DeleteFunc(tree, func(name string) bool { return name == harness })
	}
	for _, names := range []*[]string{&tree, &held} {
		slices.Sort(*names)
		*names = slices.Compact(*names)
	}
	if !slices.Equal(tree, held) {
		t.Fatalf("the tree's plugins are %v, and the projects here are of %v", tree, held)
	}
}

// TestCheckWithAnOrdinaryConfig. Risk: an ordinary config that a release reads
// and the next one refuses, or a reader added that nothing here holds.
func TestCheckWithAnOrdinaryConfig(t *testing.T) {
	onHostedRunner(t)
	var waiting []string
	for _, p := range projects {
		if !moved(t, p.plugin) {
			waiting = append(waiting, p.plugin)
			continue
		}
		p := p.on(runtime.GOOS)
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			out := check(t, p, bundle(t, p.plugin))
			if err := judge(p, out); err != nil {
				t.Errorf("%v\n%s", err, out.text)
			}
		})
	}
	slices.Sort(waiting)
	waiting = slices.Compact(waiting)
	t.Logf("not moved yet (plugin contract 3, not checked): %d: %s", len(waiting), strings.Join(waiting, " "))
}

// referenced are the plugins whose built file the tool never reads: check compares the project's own config with what
// the release gives. good meets it, weak does not. changie and goreleaser are judged only by a gragas whose own rows
// for them give way to a plugin, so their rows need the pin at one.
var referenced = []struct {
	plugin, file, good, weak string
	bound                    binding
}{
	{
		plugin: "changie", file: ".changie.yaml", bound: binding{key: "unreleasedDir", value: `"unreleased"`},
		good: "unreleasedDir: unreleased\n", weak: "unreleasedDir: next\n",
	},
	{
		plugin: "vitest", file: "vitest.config.ts", bound: binding{key: "passWithNoTests", value: "false"},
		good: "import { defineConfig } from 'vitest/config'\nexport default defineConfig({ test: { passWithNoTests: false } })\n", weak: "import { defineConfig } from 'vitest/config'\nexport default defineConfig({ test: { passWithNoTests: true } })\n",
	},
	{
		plugin: "goreleaser", file: ".goreleaser.yaml", bound: binding{key: "archives", value: `["LICENSE", "NOTICE"]`},
		good: "archives:\n  - files: [LICENSE, NOTICE]\n", weak: "archives:\n  - files: [LICENSE]\n",
	},
}

// TestAGoProjectWithNoModuleIsTold. Risk: a project with no go.mod is given go's lines, which end on ./... and fail
// there, or is given none and not told why.
func TestAGoProjectWithNoModuleIsTold(t *testing.T) {
	onHostedRunner(t)
	if !moved(t, "go") {
		t.Fatal("the go plugin is not moved")
	}
	p := project{name: "go with no go.mod", plugin: "go", want: notReady, met: "one", missed: "two", noModule: true}
	out := check(t, p, bundle(t, p.plugin))
	const why = "no go.mod lies in this folder or above it, and the plugin of go says that its tool needs one"
	said := strings.Join(strings.Fields(out.init), " ")
	if !strings.Contains(said, why) || strings.Contains(said, "go-analyzers --config") {
		t.Errorf("init gives a line of go, or no reason for none\n%s", out.init)
	}
	if !strings.Contains(said, why+": run it in the module's folder") {
		t.Errorf("init does not say why no hook line runs go\n%s", out.init)
	}
	rows := slices.Collect(maps.Values(out.notChecked))
	if !slices.ContainsFunc(rows, func(msg string) bool {
		return strings.Contains(msg, "whether CI runs go,") && strings.Contains(msg, why)
	}) {
		t.Errorf("check does not say why CI is asked no step of go\n%s", out.text)
	}
}

// TestCheckComparesAReferenceConfig. Risk: a plugin whose built file the tool never reads and whose rules check then
// drops, so a config weaker than the release's passes, or one it says it did not check.
func TestCheckComparesAReferenceConfig(t *testing.T) {
	onHostedRunner(t)
	for _, c := range referenced {
		for _, config := range []struct {
			name, text string
			weaker     bool
		}{{"meets it", c.good, false}, {"is weaker", c.weak, true}} {
			t.Run(c.plugin+" "+config.name, func(t *testing.T) {
				t.Parallel()
				p := project{
					name: c.plugin, plugin: c.plugin, met: config.name, bound: []binding{c.bound},
					after: map[string]string{c.file: config.text},
					// Windows reads no #! line, so no Vitest is named to it there, and no other referenced tool is.
					noTool: onWindows,
				}
				out := check(t, p, bundle(t, c.plugin))
				// With no tool the config is compared all the same: check says the tool is not ready and still reports
				// a weaker config.
				if row := out.notChecked[out.tool]; (row != "") != p.noTool || (p.noTool && !strings.Contains(row, reasons[notReady])) {
					t.Errorf("the row of %s is %q\n%s", out.tool, row, out.text)
				}
				found := slices.ContainsFunc(out.findings, func(f string) bool { return strings.Contains(f, c.file) })
				if found != config.weaker {
					t.Errorf("a finding on %s is %v, want %v\n%s", c.file, found, config.weaker, out.text)
				}
			})
		}
	}
}

// TestCheckHoldsAShellcheckrcAgainstTheRules. Risk: a project's own .shellcheckrc switches a code off that a rule
// holds, and check passes it. The run reads no rc file, but a run by hand or by an editor does. So an own rc file is a
// finding, whatever it sets. How compare judges a line is held by the plugin's own tests, not here.
func TestCheckHoldsAShellcheckrcAgainstTheRules(t *testing.T) {
	onHostedRunner(t)
	for _, c := range []struct {
		name, rc string
	}{
		{"no rc file", ""},
		{"loosens nothing", "extended-analysis=true\n"},
		{"switches a held code off", "disable=SC2086\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := project{name: "shellcheck", plugin: "shellcheck", want: refused, met: "SC2086", missed: "SC2154"}
			if c.rc != "" {
				p.after = map[string]string{".shellcheckrc": c.rc}
			}
			out := check(t, p, bundle(t, p.plugin))
			if c.rc == "" {
				if slices.ContainsFunc(out.findings, func(f string) bool { return strings.Contains(f, ".shellcheckrc") }) {
					t.Errorf("a finding on an rc file the project does not have\n%s", out.text)
				}
				return
			}
			fix := "move its lines to .gragas/presets/" + out.tool + "/project.json and delete it"
			failing := slices.DeleteFunc(slices.Clone(out.findings), func(f string) bool {
				return !strings.Contains(f, `"kind":"tool-config"`) || !strings.Contains(f, `"fails":true`)
			})
			if !reported(failing, fix, ".shellcheckrc") {
				t.Errorf("no failing tool-config finding for .shellcheckrc\n%s", out.text)
			}
		})
	}
}

// ownConfigs are projects that keep a config the tool takes by itself. Each file of named is a finding, whatever it
// sets, and no file of quiet is one: the tool does not read it.
var ownConfigs = []struct {
	name, plugin string
	met, missed  string
	files        map[string]string
	named, quiet []string
}{
	{
		name: "zizmor, a must rule off below .github", plugin: "zizmor", met: "template-injection", missed: "artipacked",
		files: map[string]string{".github/zizmor.yml": "rules:\n  template-injection:\n    disable: true\n"},
		named: []string{".github/zizmor.yml"},
	},
	{
		name: "zizmor, nothing of the rulebook's below .github", plugin: "zizmor", met: "template-injection", missed: "artipacked",
		files: map[string]string{".github/zizmor.yaml": "rules: {}\n"},
		named: []string{".github/zizmor.yaml"},
	},
	{
		name: "zizmor, two below .github", plugin: "zizmor", met: "template-injection", missed: "artipacked",
		files: map[string]string{
			".github/zizmor.yml":  "rules:\n  template-injection:\n    disable: true\n",
			".github/zizmor.yaml": "rules: {}\n",
		},
		named: []string{".github/zizmor.yml", ".github/zizmor.yaml"},
	},
	{
		name: "zizmor, one below .github and one at the root", plugin: "zizmor", met: "template-injection", missed: "artipacked",
		files: map[string]string{".github/zizmor.yml": "rules: {}\n", "zizmor.yml": "rules: {}\n"},
		named: []string{".github/zizmor.yml", "zizmor.yml"},
	},
	{
		name: "actionlint, a must rule off below .github", plugin: "actionlint", met: "syntax-check", missed: "expression",
		files: map[string]string{".github/actionlint.yaml": "paths:\n  \"**/*.yml\":\n    ignore: [\".+\"]\n"},
		named: []string{".github/actionlint.yaml"},
	},
	{
		name: "actionlint, nothing of the rulebook's below .github", plugin: "actionlint", met: "syntax-check", missed: "expression",
		files: map[string]string{".github/actionlint.yml": "self-hosted-runner:\n  labels: []\n"},
		named: []string{".github/actionlint.yml"},
	},
	{
		name: "actionlint, two below .github", plugin: "actionlint", met: "syntax-check", missed: "expression",
		files: map[string]string{
			".github/actionlint.yaml": "paths:\n  \"**/*.yml\":\n    ignore: [\".+\"]\n",
			".github/actionlint.yml":  "self-hosted-runner:\n  labels: []\n",
		},
		named: []string{".github/actionlint.yaml", ".github/actionlint.yml"},
	},
	{
		name: "actionlint, a root file it does not read", plugin: "actionlint", met: "syntax-check", missed: "expression",
		files: map[string]string{".github/actionlint.yaml": "{}\n", "actionlint.yaml": "{}\n"},
		named: []string{".github/actionlint.yaml"},
		quiet: []string{"actionlint.yaml"},
	},
}

// TestCheckReportsAConfigTheToolTakesByItself. Risk: a config below .github/ that switches a must rule off while check
// is green.
func TestCheckReportsAConfigTheToolTakesByItself(t *testing.T) {
	onHostedRunner(t)
	for _, c := range ownConfigs {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := project{name: c.name, plugin: c.plugin, want: notReady, met: c.met, missed: c.missed, after: c.files}
			out := check(t, p, bundle(t, c.plugin))
			fix := "move its lines to .gragas/presets/" + out.tool + "/project.yml and delete it"
			for _, file := range c.named {
				if !reported(out.findings, fix, file) {
					t.Errorf("no finding for %s\n%s", file, out.text)
				}
			}
			for _, file := range c.quiet {
				if reported(out.findings, fix, file) {
					t.Errorf("a finding for %s, which %s does not read\n%s", file, out.tool, out.text)
				}
			}
		})
	}
}

// reported says whether a finding with this fix names file itself, not one that only ends in its name.
func reported(findings []string, fix, file string) bool {
	named := regexp.MustCompile(`(^|[^/.\w-])` + regexp.QuoteMeta(file) + `($|[^\w])`)
	return slices.ContainsFunc(findings, func(f string) bool { return strings.Contains(f, fix) && named.MatchString(f) })
}

// TestAFindingNamesItsFileAlone. Risk: a case that passes on another file's finding, or a quiet file that no finding
// could turn red.
func TestAFindingNamesItsFileAlone(t *testing.T) {
	t.Parallel()
	const fix = "delete it"
	below := []string{`{"msg":"x takes .github/x.yml when it runs","fix":"delete it"}`}
	root := []string{`{"msg":"x takes x.yml when it runs","fix":"delete it"}`}
	for _, c := range []struct {
		findings []string
		file     string
		want     bool
	}{
		{below, ".github/x.yml", true},
		{below, "x.yml", false},
		{root, "x.yml", true},
		{root, ".github/x.yml", false},
		{[]string{`{"msg":"x takes x.yml when it runs","fix":"keep it"}`}, "x.yml", false},
	} {
		if got := reported(c.findings, fix, c.file); got != c.want {
			t.Errorf("reported(%q, %q) is %v, want %v", c.findings, c.file, got, c.want)
		}
	}
}

// moved says whether the plugin's bundle is on contract 4, the one the pinned gragas speaks. A bundle on 3 is not
// moved yet: nothing here is asked of it, and none of it counts as passed. Any other contract, or none, fails the
// test.
func moved(t *testing.T, plugin string) bool {
	t.Helper()
	switch contract := readManifest(t, bundle(t, plugin))["contract"]; contract {
	case float64(4):
		return true
	case float64(3):
		return false
	default:
		t.Fatalf("%s is on the contract %v, neither 4 nor 3", plugin, contract)
		return false
	}
}

// suitsThePlant says whether a manifest that says true turns p's case red: p is read through the plugin, and only
// because its manifest says config_loads_code false over a JSON or YAML config. A TOML config is not judged so.
func suitsThePlant(t *testing.T, p project) bool {
	t.Helper()
	if p.want != read || readManifest(t, bundle(t, p.plugin))["config_loads_code"] != false {
		return false
	}
	for name := range p.files {
		switch filepath.Ext(name) {
		case ".json", ".yml", ".yaml":
		default:
			return false
		}
	}
	return true
}

// TestAManifestThatSaysItsConfigLoadsCodeIsRed: the case that reads a YAML
// config fails over a bundle whose manifest says the config can load code.
// Risk: a judgement that passes a config check never read.
func TestAManifestThatSaysItsConfigLoadsCodeIsRed(t *testing.T) {
	onHostedRunner(t)
	t.Parallel()
	p, anyMoved, found := project{}, false, false
	for _, each := range projects {
		if !moved(t, each.plugin) {
			continue
		}
		anyMoved = true
		if !found && suitsThePlant(t, each) {
			p, found = each, true
		}
	}
	if !anyMoved {
		t.Skip("not run: no plugin of the projects is moved yet (all on plugin contract 3), so nothing is judged either")
	}
	if !found {
		t.Fatal("some plugins are moved and judged, and no project of a moved one reads a JSON or YAML config of a manifest that says config_loads_code false: the judge is not proven here")
	}
	// a bundle is added from a folder <name>/<version>
	from := bundle(t, p.plugin)
	dir := filepath.Join(owned(t), p.plugin, filepath.Base(from))
	if err := os.CopyFS(dir, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plugin.json")
	manifest := readManifest(t, dir)
	manifest["config_loads_code"] = true
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(data)+"\n")
	// the project is made as for a refusal, with no linter: the refusal comes
	// before one is looked for, and a read without it would fail otherwise
	made := p
	made.want = refused
	out := check(t, made, dir)
	err = judge(p, out)
	if err == nil || !strings.Contains(err.Error(), reasons[refused]) {
		t.Errorf("the case that reads %s gave %v over a manifest that says true, want it red on the refusal\n%s", p.name, err, out.text)
	}
}

// atRoot are the plugins whose tool takes a config from the repository's root, each with a file there that switches a
// rule off.
var atRoot = []struct{ plugin, met, missed, file, text string }{
	{"zizmor", "template-injection", "artipacked", ".github/zizmor.yml", "rules:\n  template-injection:\n    disable: true\n"},
	{"actionlint", "syntax-check", "expression", ".github/actionlint.yaml", "paths:\n  \"**/*.yml\":\n    ignore: [\".+\"]\n"},
}

// TestCheckNamesAConfigAtTheRepositorysRoot: a project in app/. check names the config at the root and ends on 1. It
// ends on 0 without it, and over a manifest with config.at_repository taken out, where it does not name it. Risk: the file switches a rule off for
// a person's own run while check is green.
func TestCheckNamesAConfigAtTheRepositorysRoot(t *testing.T) {
	onHostedRunner(t)
	for _, c := range atRoot {
		for _, run := range []struct {
			name         string
			file, member bool
		}{{"with the file", true, true}, {"without it", false, true}, {"with the member taken out", true, false}} {
			t.Run(c.plugin+" "+run.name, func(t *testing.T) {
				t.Parallel()
				p := project{name: c.plugin, plugin: c.plugin, want: read, met: c.met, missed: c.missed, folder: "app"}
				if run.file {
					p.after = map[string]string{c.file: c.text}
				}
				from := bundle(t, c.plugin)
				if !run.member {
					from = notAtRepository(t, c.plugin, from)
				}
				out := check(t, p, from)
				named := reported(out.findings, "move its lines to app/.gragas/presets/"+out.tool+"/", c.file)
				want, code := run.file && run.member, 0
				if want {
					code = 1
				}
				if named != want {
					t.Errorf("a finding for %s is %v, want %v\n%s", c.file, named, want, out.text)
				}
				if out.code != code {
					t.Errorf("check ended %d, want %d\n%s", out.code, code, out.text)
				}
			})
		}
	}
}

// notAtRepository is a copy of the plugin's bundle whose manifest does not say that the tool takes a config from the
// repository's root.
func notAtRepository(t *testing.T, plugin, from string) string {
	t.Helper()
	// a bundle is added from a folder <name>/<version>
	dir := filepath.Join(owned(t), plugin, filepath.Base(from))
	if err := os.CopyFS(dir, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	manifest := readManifest(t, dir)
	config, _ := manifest["config"].(map[string]any)
	needs, _ := manifest["needs"].([]any)
	without := slices.DeleteFunc(slices.Clone(needs), func(n any) bool { return n == "config-at-repository" })
	if config["at_repository"] != true || len(without) == len(needs) {
		t.Fatalf("the manifest of %s does not say at_repository and config-at-repository, so nothing is taken out", plugin)
	}
	delete(config, "at_repository")
	manifest["needs"] = without
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "plugin.json"), string(data)+"\n")
	return dir
}

// result is what check --json said of the project.
type result struct {
	// tool is the one the bundle's manifest names.
	tool       string
	findings   []string
	notChecked map[string]string
	text       string
	// code is how check ended.
	code int
	// init is what init printed as it planned and wired the project.
	init string
}

// TestASandboxedRowWantsTheMissingBlockOnWindows. Risk: a row asks Windows for a sentence gragas cannot reach there.
func TestASandboxedRowWantsTheMissingBlockOnWindows(t *testing.T) {
	want := map[string]outcome{"gitleaks": noBlock, "lychee": noBlock, "vale": noBlock, "oasdiff": noBlock, "go": noBlock, "ast-grep": notReady}
	for _, p := range projects {
		expected, held := want[p.name]
		if !held {
			continue
		}
		delete(want, p.name)
		if got := p.on("windows").want; got != expected {
			t.Errorf("%s on windows wants outcome %d, want %d", p.name, got, expected)
		}
		if got := p.on("linux").want; got != p.want {
			t.Errorf("%s on linux wants outcome %d, want %d", p.name, got, p.want)
		}
	}
	if len(want) != 0 {
		t.Errorf("no row for %v", want)
	}
}

// judge is nil where check did with the project what it says it does.
func judge(p project, r result) error {
	// Two readers of one tool's config: gragas shuts both out, and the rules go unchecked, whatever else a row says.
	for _, msg := range r.notChecked {
		if strings.Contains(msg, "one of the two has to go") {
			return fmt.Errorf("check holds a reader of its own beside a plugin: %s", msg)
		}
	}
	row, unchecked := r.notChecked[r.tool]
	// gragas writes "(<tool> <key>)" where it reads a config itself, and names the rule in the finding's entity where
	// the plugin compares it.
	has := func(key string) bool {
		return slices.ContainsFunc(r.findings, func(f string) bool {
			return strings.Contains(f, "("+r.tool+" "+key+")") || strings.Contains(f, `"entity":"`+r.tool+" "+key+`"`)
		})
	}
	if p.want != read {
		if !unchecked || !strings.Contains(row, reasons[p.want]) {
			return fmt.Errorf("the rules of %s: the not-checked row is %q, want one that says %q", r.tool, row, reasons[p.want])
		}
		return nil
	}
	if unchecked {
		return fmt.Errorf("the config of %s was not read: %s", r.tool, row)
	}
	if has(p.met) || !has(p.missed) {
		return fmt.Errorf("the config of %s: want a finding for %s and none for %s, got %q", r.tool, p.missed, p.met, r.findings)
	}
	return nil
}

// hosted refuses anywhere but on a GitHub-hosted runner, as gate/load.sh does.
func hosted(getenv func(string) string) error {
	if getenv("GITHUB_ACTIONS") != "true" || getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		return errors.New("refused: this approves a plugin, so it runs on a GitHub-hosted runner alone")
	}
	return nil
}

// onHostedRunner fails the test where hosted refuses. It never skips: a skipped
// test reads as a green one.
func onHostedRunner(t *testing.T) {
	t.Helper()
	if err := hosted(os.Getenv); err != nil {
		t.Fatal(err)
	}
}

// TestOnlyAHostedRunnerApproves. Risk: a run on someone's own machine that
// approves a plugin.
func TestOnlyAHostedRunnerApproves(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		actions, runner string
		refused         bool
	}{
		"a hosted runner":   {"true", "github-hosted", false},
		"neither set":       {"", "", true},
		"actions alone":     {"true", "", true},
		"runner alone":      {"", "github-hosted", true},
		"a self-hosted one": {"true", "self-hosted", true},
		"actions not true":  {"1", "github-hosted", true},
	} {
		env := map[string]string{"GITHUB_ACTIONS": c.actions, "RUNNER_ENVIRONMENT": c.runner}
		if err := hosted(func(key string) string { return env[key] }); (err != nil) != c.refused {
			t.Errorf("%s: got %v, want refused %v", name, err, c.refused)
		}
	}
}

// check makes the project, adds and approves the bundle, and runs gragas check
// in it, in a new home, with a settings file of its own that sets the sandbox
// as sandboxOf says. Where a linter is needed, that file names a tools file, and that
// names the linter in a folder outside the project.
func check(t *testing.T, p project, bundleDir string) result {
	t.Helper()
	onHostedRunner(t)
	top, home := owned(t), owned(t)
	dir := filepath.Join(top, filepath.FromSlash(p.folder))
	manifest := readManifest(t, bundleDir)
	tool, _ := manifest["tool"].(string)
	version, _ := manifest["version"].(string)
	if tool == "" || version == "" {
		t.Fatalf("the manifest of %s names no tool or no version", p.plugin)
	}
	targets, _ := manifest["targets"].([]any)
	if len(targets) == 0 {
		t.Fatalf("the manifest of %s names no target", p.plugin)
	}
	target := fmt.Sprint(targets[0])
	// A plugin that builds its file is compared with what a release holds: a
	// book in a folder holds no built file, so its project pins a release.
	provides, _ := manifest["provides"].([]any)
	builds := slices.Contains(provides, any("build"))

	files := map[string]string{}
	if !builds {
		files = book(p, tool, target)
	}
	if !p.noModule {
		files["go.mod"] = "module example.invalid/project\n\ngo 1.25\n"
	}
	files["main.go"] = "package main\n\nfunc main() {}\n"
	for name, text := range p.files {
		files[name] = text
	}
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	run(t, top, nil, "git", "init", "--quiet")
	bin := gragas(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(freshHome(home), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	// A refusal comes before any tool is looked for, so only a read needs one.
	program := ""
	if of, ok := programs[p.plugin]; ok && p.want == read {
		var err error
		if program, err = of(); err != nil {
			t.Fatal(err)
		}
	}
	settings := ""
	if p.plugin == "vitest" && !onWindows {
		settings = vitestSettings(t, sandboxOf(p.want))
		env = append(env, "PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else if p.plugin == "biome" && !onWindows {
		settings = biomeSettings(t, sandboxOf(p.want))
		env = append(env, "PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else if tool, ok := referencedTools[p.plugin]; ok && !onWindows {
		settings = referencedSettings(t, p.plugin, tool, sandboxOf(p.want))
	} else if version := unnamed[p.plugin]; program != "" && version != "" {
		settings = toolSettings(t, p.plugin+"@"+version, program, sandboxOf(p.want))
	} else {
		settings = settingsFile(t, bundleDir, program, sandboxOf(p.want))
	}
	env = append(env, "GRAGAS_CONFIG="+settings)
	said := ""

	abs, err := filepath.Abs(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	id := p.plugin + "@" + version
	if builds {
		made, err := released(p, tool, target, abs, id, manifest)
		if err != nil {
			t.Fatal(err)
		}
		env = append(env, "GRAGAS_BASE_REF=base", "COLUMNS=10000")
		said = pinRelease(t, top, dir, env, bin, made, p, tool, manifest)
		if len(p.after) > 0 {
			for name, text := range p.after {
				write(t, filepath.Join(top, filepath.FromSlash(name)), text)
			}
			run(t, dir, env, "git", "add", "-A")
			run(t, dir, env, "git", "commit", "--quiet", "-m", "the project's own config")
			run(t, dir, env, "git", "branch", "--force", "base")
		}
	} else {
		// The project pins the book in its folder book, and gragas takes a
		// plugin there alone: the project reads the plugins that folder holds.
		if err := approve(filepath.Join(dir, "book"), dir, env, bin, abs, id); err != nil {
			t.Fatal(err)
		}
	}

	out := checked(t, dir, env, bin, tool)
	out.init = said
	if p.kept != nil {
		p.kept(dir, env, bin)
	}
	return out
}

// ownNode is a folder that holds a copy of node, for the head of a run's PATH.
// The runner keeps node in a folder its group can write, which a run leaves out,
// and a link would lead back there.
func ownNode(t *testing.T) string {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(node)
	if err != nil {
		t.Fatal(err)
	}
	dir := owned(t)
	if err := os.WriteFile(filepath.Join(dir, "node"), data, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

// output runs name in dir and gives what it wrote and its exit code, which is the caller's to judge.
func output(t *testing.T, dir string, env []string, name string, args ...string) (stdout []byte, stderr string, code int) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	var errs strings.Builder
	cmd.Stderr = &errs
	stdout, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return stdout, errs.String(), cmd.ProcessState.ExitCode()
}

// checked runs gragas check in dir and reads its document for the tool.
func checked(t *testing.T, dir string, env []string, bin, tool string) result {
	t.Helper()
	// The exit code is the findings' and the unchecked rows' business: the
	// document is what is judged.
	stdout, stderr, code := output(t, dir, env, bin, "check", "--json")
	r := result{tool: tool, notChecked: map[string]string{}, text: string(stdout) + stderr, code: code}
	var doc any
	if err := json.Unmarshal(stdout, &doc); err != nil {
		t.Fatalf("check --json gave no JSON document: %v\n%s", err, r.text)
	}
	held, ok := find(doc, "not_checked")
	if !ok {
		t.Fatalf("check --json holds no not_checked\n%s", r.text)
	}
	rows, _ := held["not_checked"].([]any)
	for _, row := range rows {
		m, _ := row.(map[string]any)
		tool, _ := m["tool"].(string)
		msg, _ := m["msg"].(string)
		r.notChecked[tool] += msg
	}
	findings, _ := held["findings"].([]any)
	for _, f := range findings {
		data, err := json.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		r.findings = append(r.findings, string(data))
	}
	return r
}

// approve adds the bundle to the book in the folder rulebook, and approves it
// from the folder at, which reads that book.
func approve(rulebook, at string, env []string, bin, bundle, id string) error {
	if out, code := try(rulebook, env, bin, "plugin", "add", bundle); code != 6 {
		return fmt.Errorf("plugin add without --apply ended %d, want 6\n%s", code, out)
	}
	if err := done(rulebook, env, bin, "plugin", "add", bundle, "--apply"); err != nil {
		return err
	}
	shown, _ := try(at, env, bin, "plugin", "approve", id)
	line := regexp.MustCompile(`gragas plugin approve ` + regexp.QuoteMeta(id) + ` --digest (sha256:[0-9a-f]{64}) --apply`).
		FindStringSubmatch(strings.Join(strings.Fields(shown), " "))
	if line == nil {
		return fmt.Errorf("the approval screen ends on no line to type\n%s", shown)
	}
	return done(at, env, bin, "plugin", "approve", id, "--digest", line[1], "--apply")
}

// done is try where only an end of 0 will do.
func done(dir string, env []string, name string, args ...string) error {
	if out, code := try(dir, env, name, args...); code != 0 {
		return fmt.Errorf("%s %s ended %d\n%s", name, strings.Join(args, " "), code, out)
	}
	return nil
}

// release is a release of the small book: the bare repository that holds its
// tag, and its version.
type release struct{ from, version string }

// releases holds one release for each bundle and pair of keys, so the cases
// that differ in the project's config alone share it.
var releases sync.Map

func released(p project, tool, target, bundle, id string, manifest map[string]any) (release, error) {
	once, _ := releases.LoadOrStore(fmt.Sprint(bundle, p.met, p.missed, p.bound, p.glob), sync.OnceValues(func() (release, error) {
		return releaseBook(p, tool, target, bundle, id, manifest)
	}))
	return once.(func() (release, error))()
}

// releaseBook writes the small book as a repository of its own, adds and
// approves the bundle there, has gragas write the built file, and releases and
// tags it.
func releaseBook(p project, tool, target, bundle, id string, manifest map[string]any) (release, error) {
	none := release{}
	top, err := os.MkdirTemp(built, "release")
	if err != nil {
		return none, err
	}
	// The long name: on Windows the temp folder comes as a short (8.3) one, and
	// the pin and the printed lines carry this path.
	if top, err = confine.Final(top); err != nil {
		return none, err
	}
	files := tables(p, tool, target)
	// The files the plugin's build reads from the book, with no settings.
	build, ok := manifest["build"].(map[string]any)
	if !ok {
		return none, fmt.Errorf("the manifest of %s provides build and holds no build object", p.plugin)
	}
	inputs, ok := build["inputs"].([]any)
	if !ok {
		return none, fmt.Errorf("the manifest of %s holds no build.inputs list", p.plugin)
	}
	for _, input := range inputs {
		files[fmt.Sprintf("presets/%s/%v", tool, input)] = "{}\n"
	}
	rulebook, out, home := filepath.Join(top, "book"), filepath.Join(top, "releases"), filepath.Join(top, "home")
	for name, text := range files {
		path := filepath.Join(rulebook, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return none, err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return none, err
		}
	}
	for _, dir := range []string{out, home, filepath.Join(top, "checkers")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return none, err
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return none, err
	}
	bin, err := pinned()
	if err != nil {
		return none, err
	}
	env := append(freshHome(home), "GRAGAS_GIT="+git)
	// gragas asks git's config who tags the release, and hands git nothing of
	// the environment, so the book's own config names a made-up person.
	for _, args := range [][]string{
		{"init", "--quiet"},
		{"config", "user.name", "Example Person"},
		{"config", "user.email", "person@example.invalid"},
	} {
		if err := done(rulebook, env, git, args...); err != nil {
			return none, err
		}
	}
	if err := approve(rulebook, rulebook, env, bin, bundle, id); err != nil {
		return none, err
	}
	for _, step := range [][]string{
		{bin, "preset", "--apply"},
		{git, "add", "-A"},
		{git, "commit", "--quiet", "-m", "the small book"},
		{bin, "release", "--releases", out, "--checkers", filepath.Join(top, "checkers"), "--apply"},
	} {
		if err := done(rulebook, env, step[0], step[1:]...); err != nil {
			return none, err
		}
	}
	made, err := os.ReadDir(out)
	if err != nil || len(made) != 1 {
		return none, fmt.Errorf("%s holds %d releases, want one: %w", out, len(made), err)
	}
	bare := filepath.ToSlash(filepath.Join(top, "book.git"))
	for _, step := range [][]string{
		{bin, "release", "tag", filepath.Join(out, made[0].Name()), "--apply"},
		{git, "clone", "--quiet", "--bare", rulebook, bare},
	} {
		if err := done(rulebook, env, step[0], step[1:]...); err != nil {
			return none, err
		}
	}
	return release{from: bare, version: made[0].Name()}, nil
}

// approveRelease approves the release made as init's plan says to, and gives that plan and the release's content hash.
func approveRelease(t *testing.T, dir string, env []string, bin string, made release, words []string) (plan, hash string) {
	t.Helper()
	// Without --apply nothing is written, and the plan ends not ready.
	plan, _ = try(dir, env, bin, words...)
	line := regexp.MustCompile(`plugin approve --from \S+ --version \S+ --content-hash (t2:[0-9a-f]{64})(?: --digest (sha256:[0-9a-f]{64}))?`).
		FindStringSubmatch(strings.Join(strings.Fields(plan), " "))
	if line == nil {
		t.Fatalf("init's plan names no release to approve\n%s", plan)
	}
	approval := []string{"plugin", "approve", "--from", made.from, "--version", made.version, "--content-hash", line[1]}
	look := approval
	if line[2] != "" {
		look = append(slices.Clone(approval), "--digest", line[2])
	}
	shown, _ := try(dir, env, bin, look...)
	digests := regexp.MustCompile(`--digest (sha256:[0-9a-f]{64}) --apply`).FindAllStringSubmatch(strings.Join(strings.Fields(shown), " "), -1)
	if len(digests) == 0 {
		t.Fatalf("the approval of the release ends on no line to type\n%s", shown)
	}
	run(t, dir, env, bin, append(approval, "--digest", digests[len(digests)-1][1], "--apply")...)
	return plan, line[1]
}

// pinRelease has the project in dir pin made the way a user does: init's plan
// names the release to approve, the approval's own screen ends on the digest,
// and init then writes the pin and places the built files. The plugin's run
// line goes into a CI file, so nothing is asked of the project that it lacks.
// It gives what init's plan said, and what init --apply said where the case does
// not answer it.
func pinRelease(t *testing.T, top, dir string, env []string, bin string, made release, p project, tool string, manifest map[string]any) string {
	t.Helper()
	words := []string{"init", "--kind", "project", "--rulebook", "example", "--from", made.from, "--version", made.version, "--tags", "part:go"}
	said, hash := approveRelease(t, dir, env, bin, made, words)
	if p.initAt != nil {
		p.initAt(append(slices.Clone(words), "--content-hash", hash))
	} else {
		applied, code := try(dir, env, bin, append(words, "--apply")...)
		if code != 0 {
			t.Fatalf("init --apply ended %d\n%s", code, applied)
		}
		said += applied
	}
	run(t, dir, env, bin, "fetch", "--apply")
	wiring, _ := manifest["wiring"].(map[string]any)
	if runLine, _ := wiring["run_line"].(string); runLine != "" {
		in := ""
		if p.folder != "" {
			in = "        working-directory: " + p.folder + "\n"
		}
		ci := "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n" + in + "      - run: " + runLine + "\n" + in
		if p.noModule {
			// gragas asks for no step of a tool that has no module to run in.
			ci = "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n"
		}
		write(t, filepath.Join(top, ".github", "workflows", "ci.yml"), ci)
	}
	commit := func() {
		t.Helper()
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", "the project")
		run(t, dir, env, "git", "branch", "--force", "base")
	}
	commit()
	// The project as init left it, with the built file placed: where the case's
	// config is to be read, the tool has no row of not checked. Risk: a built
	// file the tool cannot read the config of. The placed file sets the missed
	// key and the project's own does not, so no finding for it shows that check
	// read the placed file.
	if p.want == read && !p.ownLines {
		out := checked(t, dir, env, bin, tool)
		msg, there := out.notChecked[tool]
		if err := leftAs(p, msg, there); err != nil {
			t.Errorf("the project as init left it: %s: %v\n%s", tool, err, out.text)
		}
		if missed := "(" + tool + " " + p.missed + ")"; !p.compared && slices.ContainsFunc(out.findings, func(f string) bool { return strings.Contains(f, missed) }) {
			t.Errorf("the project as init left it: a finding for %s, so the placed file was not read\n%s", missed, out.text)
		}
	}
	if p.folder != "" || p.ownLines {
		return said
	}
	// check reads a file the release placed before the project's own config,
	// and what is held from here is the project's own: the placed file is taken
	// away. It must be there, which shows that init placed it.
	// Its name is the first the manifest places, else the first it builds, as preset_of in gate/load.sh takes it.
	var name string
	if place, _ := manifest["place"].([]any); len(place) > 0 {
		name, _ = place[0].(string)
	}
	if build, _ := manifest["build"].(map[string]any); name == "" {
		if names, _ := build["names"].([]any); len(names) > 0 {
			name, _ = names[0].(string)
		}
	}
	if name == "" || strings.ContainsAny(name, "*?[") {
		t.Fatalf("the manifest of %s provides build and names no file it places or builds", p.plugin)
	}
	if err := os.Remove(filepath.Join(dir, ".gragas", "presets", tool, name)); err != nil {
		t.Fatalf("init placed no file of %s: %v", p.plugin, err)
	}
	commit()
	return said
}

// leftAs is nil where the tool's row on the project as init left it is the case's: with noTool the one that says the
// tool is not ready, else none.
func leftAs(p project, msg string, there bool) error {
	switch {
	case p.noTool:
		if !there || !strings.Contains(msg, reasons[notReady]) {
			return fmt.Errorf("the row is %q, want one that says %q", msg, reasons[notReady])
		}
	case there:
		return fmt.Errorf("it is not checked: %s", msg)
	}
	return nil
}

// TestACaseWithNoToolWantsItsRow. Risk: a system where no tool is named passes with any row, or with none.
func TestACaseWithNoToolWantsItsRow(t *testing.T) {
	missing := "vitest rules were not checked: vitest " + reasons[notReady] + ": it is not found"
	if err := leftAs(project{noTool: true}, missing, true); err != nil {
		t.Errorf("the row of a missing tool: %v", err)
	}
	if leftAs(project{noTool: true}, "", false) == nil {
		t.Error("no row passes where no tool is named")
	}
	if leftAs(project{noTool: true}, "vitest rules were not checked: "+reasons[refused], true) == nil {
		t.Error("another row passes where no tool is named")
	}
	if leftAs(project{}, missing, true) == nil {
		t.Error("the row of a missing tool passes where the tool is named")
	}
}

// find is the object below v that holds key.
func find(v any, key string) (map[string]any, bool) {
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[key]; ok {
			return v, true
		}
		for _, below := range v {
			if m, ok := find(below, key); ok {
				return m, true
			}
		}
	case []any:
		for _, below := range v {
			if m, ok := find(below, key); ok {
				return m, true
			}
		}
	}
	return nil, false
}

// owned is a temporary folder no other account can write: gragas reads no
// settings and runs no program below one that another can, and a umask may
// leave a new folder group-writable.
func owned(t *testing.T) string {
	t.Helper()
	// The long name, where Windows gives a short (8.3) one: git answers with it.
	dir, err := confine.Final(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// book is a project that follows the small book in its folder book: the pin,
// and the book's tables.
func book(p project, tool, target string) map[string]string {
	files := map[string]string{
		".gragas/pin.json": `{"format":1,"rulebooks":[{"name":"example","source":"book"}],"tags":["part:go"]}` + "\n",
	}
	for name, text := range tables(p, tool, target) {
		files["book/"+name] = text
	}
	return files
}

// tables is the small book, kept as tables.
func tables(p project, tool, target string) map[string]string {
	rules := ""
	glob := p.glob
	if glob == "" {
		glob = "**/*.go"
	}
	bound := p.bound
	if bound == nil {
		bound = []binding{{key: p.met}, {key: p.missed}}
	}
	scoped := false
	for i, b := range bound {
		more := ""
		if b.value != "" {
			more += `,"value":` + b.value
		}
		if b.options != "" {
			more += `,"options":` + b.options
		}
		files := fmt.Sprintf(`"files":[%q],`, glob)
		if b.noFiles {
			files = ""
		}
		if b.scoped {
			files += `"scopes":["s-1"],`
			scoped = true
		}
		rules += fmt.Sprintf(`{"id":"go.errors.%d","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",%s"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":%q,"target":%q,"entry":%q,"severity":"error","rung":0,"run_point":"push"%s}]}`+"\n", i+1, files, tool, target, b.key, more)
	}
	book := map[string]string{
		"rulebook/rulebook.json": `{
  "contract": 3,
  "name": "example",
  "version": "1.0.0",
  "kind": "base",
  "language": "en",
  "min_engine": "` + engine + `",
  "licence_rules": "CC-BY-4.0",
  "licence_presets": "CC-BY-4.0",
  "contribution": "open",
  "decision_required": false,
  "trial_releases": 1,
  "review_days": 30,
  "statement_words": 0,
  "reasoning_words": 0,
  "checker_second_reviewer": true,
  "checker_proof": "sandboxed",
  "presets_in_tree": false,
  "rule_file_dimensions": ["layer", "part", "concern"],
  "owners": [{"checker_publishers": false, "owner_id": "team-a"}],
  "layers": [{"key": "lang", "name": "Language", "parts": [{"key": "go", "name": "Go", "concerns": [{"key": "errors", "name": "Errors"}]}]}]
}
`,
		"rulebook/dimensions.jsonl": `{"description":"Layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"Part","dimension_id":"part","when_missing":"nothing"}
{"description":"Concern","dimension_id":"concern","when_missing":"nothing"}
`,
		"rulebook/tag_relations.jsonl": `{"related_tag_id":"lang","relation":"implies","tag_id":"go"}
{"related_tag_id":"go","relation":"implies","tag_id":"go.errors"}
`,
		"rulebook/tags.jsonl": `{"description":"Language","dimension_id":"layer","position":1,"tag_id":"lang"}
{"description":"Go","dimension_id":"part","position":1,"tag_id":"go"}
{"description":"Errors","dimension_id":"concern","position":1,"tag_id":"go.errors"}
`,
		"rulebook/sources.jsonl":              `{"kind":"guide","locator":"url:https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}` + "\n",
		"rulebook/tools.jsonl":                fmt.Sprintf(`{"description":"The tool of this case.","hand_written_presets":false,"parts":[],"tool_id":%q}`+"\n", tool),
		"rulebook/lang/go/rules/errors.jsonl": rules,
	}
	if scoped {
		book["rulebook/dimensions.jsonl"] += `{"description":"Where a file is","dimension_id":"path","when_missing":"nothing"}` + "\n"
		book["rulebook/tags.jsonl"] += fmt.Sprintf(`{"description":%q,"dimension_id":"path","tag_id":"path.s-1"}`+"\n", glob)
		book["rulebook/tag_matchers.jsonl"] = fmt.Sprintf(`{"matcher_kind":"path","pattern":%q,"tag_id":"path.s-1"}`+"\n", glob)
		book["rulebook/scopes.jsonl"] = fmt.Sprintf(`{"description":%q,"scope_id":"s-1"}`+"\n", fmt.Sprintf(`[] [%q] []`, glob))
		book["rulebook/scope_tags.jsonl"] = `{"is_excluded":false,"scope_id":"s-1","tag_id":"path.s-1"}` + "\n"
	}
	return book
}

// bundle is the newest bundle of the plugin in the tree.
func bundle(t *testing.T, plugin string) string {
	t.Helper()
	manifest, err := newest(plugin)
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(manifest)
}

// newest is the manifest of the plugin's highest version.
func newest(plugin string) (string, error) {
	manifests, err := filepath.Glob(filepath.Join(root, "plugins", plugin, "*", "plugin.json"))
	if err != nil || len(manifests) == 0 {
		return "", fmt.Errorf("no bundle of %s: %w", plugin, errors.Join(err, fs.ErrNotExist))
	}
	version := func(path string) []int {
		var parts []int
		for _, s := range strings.Split(filepath.Base(filepath.Dir(path)), ".") {
			n, _ := strconv.Atoi(s)
			parts = append(parts, n)
		}
		return parts
	}
	return slices.MaxFunc(manifests, func(a, b string) int { return slices.Compare(version(a), version(b)) }), nil
}

func readManifest(t *testing.T, dir string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// built is the folder the programs of the whole run are built into.
var built string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "configs")
	if err != nil {
		panic(err)
	}
	built = dir
	code := m.Run()
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(code)
}

// install runs a `go install` line into a folder of its own, and gives the one
// program it made, whatever the system names it.
func install(name string, argv []string) (string, error) {
	dir := filepath.Join(built, name)
	if out, code := try("", childEnv("GOBIN="+dir, "GOWORK=off", "GOFLAGS="), argv[0], argv[1:]...); code != 0 {
		return "", fmt.Errorf("%s: exit %d\n%s", strings.Join(argv, " "), code, out)
	}
	made, err := os.ReadDir(dir)
	if err != nil || len(made) != 1 {
		return "", fmt.Errorf("%s made %d programs in %s: %w", strings.Join(argv, " "), len(made), dir, errors.Join(err, fs.ErrNotExist))
	}
	return filepath.Join(dir, made[0].Name()), nil
}

// engine is the version the pinned gragas commit is built as.
const engine = "0.13.0"

var pinned = sync.OnceValues(func() (string, error) {
	data, err := os.ReadFile(filepath.Join(root, "gate", "pins.conf"))
	if err != nil {
		return "", err
	}
	pin := regexp.MustCompile(`(?m)^GRAGAS_PIN=([0-9a-f]{40})$`).FindSubmatch(data)
	if pin == nil {
		return "", errors.New("gate/pins.conf holds no gragas pin")
	}
	return install("gragas", []string{"go", "install", "-ldflags=-X main.version=v" + engine, "github.com/birdtable/gragas/cmd/gragas@" + string(pin[1])})
})

// programs are the tools a read case installs, each as its manifest's own install line builds it.
var programs = map[string]func() (string, error){
	"golangci-lint": installed("golangci-lint"), "gitleaks": installed("gitleaks"), "actionlint": installed("actionlint"),
	"zizmor": placedZizmor,
}

// unnamed are the versions of the programs whose manifest names no install line.
var unnamed = map[string]string{"zizmor": "1.32.0"}

// placedZizmor is the zizmor that gate/ci-prepare.sh places from tools.yaml's row.
func placedZizmor() (string, error) {
	path, err := exec.LookPath(filepath.Join(root, ".tools", "bin", "zizmor"))
	if err != nil {
		return "", err
	}
	return filepath.Abs(path)
}

func installed(name string) func() (string, error) {
	return sync.OnceValues(func() (string, error) { return fromManifest(name) })
}

func fromManifest(name string) (string, error) {
	manifest, err := newest(name)
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(manifest)
	if err != nil {
		return "", err
	}
	var m struct {
		Wiring struct {
			Install []string `json:"install"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return "", err
	}
	if len(m.Wiring.Install) == 0 {
		return "", fmt.Errorf("the %s manifest names no install line", name)
	}
	return install(name, m.Wiring.Install)
}

func gragas(t *testing.T) string {
	t.Helper()
	path, err := pinned()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// sandboxOf is the sandbox setting a case is run with. A refusal is given only
// while it is not netblock. A read on Windows, which has no block, would leave
// the linter unrun behind netblock, so it is none there, on a hosted runner and
// for a program the test installs.
func sandboxOf(want outcome) string {
	if want == refused || (want == read && onWindows) {
		return "none"
	}
	return "netblock"
}

// settingsFile gives a settings file of the run's own with the sandbox as
// given. Where program is given, it is copied into a folder of its own and
// the settings name a tools file that names it there, at the version the
// bundle's install line builds. gragas runs no program that lies in the project.
func settingsFile(t *testing.T, bundleDir, program, sandbox string) string {
	t.Helper()
	dir := owned(t)
	settings := map[string]any{"version": 1, "sandbox": sandbox}
	if program != "" {
		wiring, _ := readManifest(t, bundleDir)["wiring"].(map[string]any)
		argv, _ := wiring["install"].([]any)
		if len(argv) == 0 {
			t.Fatalf("the manifest in %s names no install line", bundleDir)
		}
		_, version, ok := strings.Cut(fmt.Sprint(argv[len(argv)-1]), "@v")
		if !ok {
			t.Fatalf("the install line in %s ends on no version: %v", bundleDir, argv)
		}
		return toolSettings(t, fmt.Sprint(readManifest(t, bundleDir)["tool"])+"@"+version, program, sandbox)
	}
	name := filepath.Join(dir, "settings.json")
	writeJSON(t, name, settings)
	return name
}

// toolSettings is a settings file with the sandbox given, whose tools file names a copy of program under key.
func toolSettings(t *testing.T, key, program, sandbox string) string {
	t.Helper()
	dir := owned(t)
	data, err := os.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	placed := filepath.Join(dir, filepath.Base(program))
	if err := os.WriteFile(placed, data, 0o755); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(dir, "tools.json")
	writeJSON(t, tools, map[string]any{"version": 1, "tools": map[string]string{key: placed}})
	name := filepath.Join(dir, "settings.json")
	writeJSON(t, name, map[string]any{"version": 1, "sandbox": sandbox, "tools": tools})
	return name
}

// referencedTools are the tools of the referenced plugins whose manifests name no install line, each at a version
// inside the plugin's tool_versions. gragas asks a tool its version before any call of a plugin, a read's too.
//
// On Windows none is named, as with Vitest: every row of referenced then wants the row that says the tool is not ready,
// and its config is compared all the same.
var referencedTools = map[string]referencedTool{
	"changie":    {version: "1.27.0", program: goInstalled("changie", "-ldflags=-X main.version=1.27.0", "github.com/miniscruff/changie@v1.27.0")},
	"goreleaser": {version: "2.20.7", program: goInstalled("goreleaser", "github.com/goreleaser/goreleaser/v2@v2.20.7")},
}

type referencedTool struct {
	version string
	program func() (string, error)
}

// goInstalled builds a tool once for the run with `go install` and the arguments given.
func goInstalled(name string, args ...string) func() (string, error) {
	return sync.OnceValues(func() (string, error) { return install(name, append([]string{"go", "install"}, args...)) })
}

// referencedSettings is a settings file whose tools file names tool, copied into a folder outside the project.
func referencedSettings(t *testing.T, name string, tool referencedTool, sandbox string) string {
	t.Helper()
	program, err := tool.program()
	if err != nil {
		t.Fatal(err)
	}
	return toolSettings(t, name+"@"+tool.version, program, sandbox)
}

// vitestVersion is the Vitest installed for the run, inside the plugin's tool_versions.
const vitestVersion = "3.2.4"

// vitestSettings is a settings file whose tools file names a Vitest installed outside the project, with no script of
// any package run: gragas takes no tool below the project.
func vitestSettings(t *testing.T, sandbox string) string {
	t.Helper()
	return npmSettings(t, "vitest@"+vitestVersion, "vitest/vitest.mjs", sandbox, "2026-12-01")
}

// npmSettings is a settings file whose tools file names, under tool@version, the script of that npm package installed
// outside the project. With sandbox "" the file does not name one.
func npmSettings(t *testing.T, tool, script, sandbox, before string) string {
	t.Helper()
	dir := owned(t)
	run(t, dir, childEnv(), "npm", "install", "--prefix", dir, "--save-exact", "--ignore-scripts", "--before="+before,
		"--no-audit", "--no-fund", tool)
	tools := filepath.Join(dir, "tools.json")
	writeJSON(t, tools, map[string]any{"version": 1, "tools": map[string]string{
		tool: filepath.Join(dir, "node_modules", filepath.FromSlash(script)),
	}})
	name := filepath.Join(dir, "settings.json")
	settings := map[string]any{"version": 1, "tools": tools}
	if sandbox != "" {
		settings["sandbox"] = sandbox
	}
	writeJSON(t, name, settings)
	return name
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(data)+"\n")
}

// freshHome is the environment with home as the home folder and nothing that
// names another one, so no settings file and no approval of the account's is
// read.
func freshHome(home string) []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		name = strings.ToUpper(name)
		return strings.HasPrefix(name, "XDG_") || strings.HasPrefix(name, "GRAGAS_")
	})
	return append(env, "HOME="+home, "USERPROFILE="+home,
		"APPDATA="+filepath.Join(home, "roaming"), "LOCALAPPDATA="+filepath.Join(home, "local"))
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

// try runs the program in dir and gives what it said and how it ended.
func try(dir string, env []string, name string, args ...string) (string, int) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return string(out), exit.ExitCode()
	case err != nil:
		return err.Error(), -1
	}
	return string(out), 0
}

// startPty starts name in dir with env on a terminal of its own.
func startPty(ctx context.Context, dir string, env []string, name string, args ...string) (*uitest.Pty, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir, cmd.Env = dir, env
	return uitest.StartPty(ctx, cmd, uitest.PtyScreenCols, 50, false, uitest.PtyScrollback(10000))
}

func run(t *testing.T, dir string, env []string, name string, args ...string) {
	t.Helper()
	if out, code := try(dir, env, name, args...); code != 0 {
		t.Fatalf("%s %s ended %d\n%s", name, strings.Join(args, " "), code, out)
	}
}

// childEnv is the environment a test's child process gets: more, and the few of this process's variables it needs.
func childEnv(more ...string) []string {
	for _, k := range []string{"PATH", "SystemRoot", "TEMP", "TMP", "TMPDIR", "HOME", "USERPROFILE", "LOCALAPPDATA", "GOCACHE", "GOMODCACHE", "GOPATH", "GOPROXY", "GOSUMDB", "GOPRIVATE", "GOTOOLCHAIN"} {
		if v, ok := os.LookupEnv(k); ok {
			more = append(more, k+"="+v)
		}
	}
	return more
}
