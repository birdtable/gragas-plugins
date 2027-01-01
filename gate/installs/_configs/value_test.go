package configs_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// keeping is a project whose own file gives a rule of the release another number.
type keeping struct {
	name, plugin string
	// glob are the files the release's rule holds in, and release its entry in the tool.
	glob    string
	release binding
	// another is the project's own line of the rule with another number, and same with the release's.
	another, same string
	// kept is the value the pin's change records for another, and built what the placed file then holds.
	kept, built string
	// script is the tool's program in its npm package, "" for a tool that is no npm package, and before the day npm
	// installs as of: after every version the install line names.
	script, before string
	// source is a file of the project the rule holds in, beside its main.go.
	source, text string
	// own is the project's config file, and config its text: before init with no line that takes the placed file, and
	// after it with that line. rule is the project's own line, "" for none.
	own    string
	config func(wired bool, rule string) string
	// atInit is a tool whose lines gragas reads at init, which is where it asks; the others it asks at upgrade, once
	// the tool's packages are installed.
	atInit bool
}

var keptCases = []keeping{{
	name: "ESLint", plugin: "eslint", glob: "**/*.js", release: binding{key: "max-lines", value: "300"},
	another: `"max-lines": ["error", 500]`, same: `"max-lines": ["error", 300]`,
	kept: "500", built: `"max-lines":\s*\[\s*"error",\s*500\b`,
	script: "eslint/bin/eslint.js", before: "2026-12-16", source: "a.js", text: "export const a = 1;\n",
	own: "eslint.config.js",
	config: func(wired bool, rule string) string {
		var imports string
		var entries []string
		if wired {
			imports = "import gragas from \"./.gragas/presets/eslint/eslint.config.mjs\";\n"
			entries = append(entries, "...gragas")
		}
		if rule != "" {
			entries = append(entries, "{ rules: { "+rule+" } }")
		}
		return imports + "export default [" + strings.Join(entries, ", ") + "];\n"
	},
}, {
	name: "stylelint", plugin: "stylelint", glob: "**/*.css", release: binding{key: "max-nesting-depth", value: "3"},
	another: `"max-nesting-depth":5`, same: `"max-nesting-depth":3`, kept: "5", built: `"max-nesting-depth":\s*\[\s*5\b`,
	script: "stylelint/bin/stylelint.mjs", before: "2026-12-15", source: "a.css", text: "a { color: red; }\n",
	own: ".stylelintrc.json",
	config: func(wired bool, rule string) string {
		return jsonConfig(wired, "./.gragas/presets/stylelint/stylelint.config.mjs", rule)
	},
}, {
	name: "html-validate", plugin: "html-validate", glob: "**/*.html",
	release: binding{key: "long-title", options: `{"maxlength":70}`},
	another: `"long-title":["error",{"maxlength":90}]`, same: `"long-title":["error",{"maxlength":70}]`,
	kept: `{"maxlength":90}`, built: `"maxlength":\s*90\b`,
	script: "html-validate/bin/html-validate.mjs", before: "2026-12-15", source: "index.html",
	text: "<!doctype html>\n<html lang=\"en\"><head><title>A page</title></head><body></body></html>\n",
	own:  ".htmlvalidate.json",
	config: func(wired bool, rule string) string {
		return jsonConfig(wired, "./.gragas/presets/html-validate/.htmlvalidate.mjs", rule)
	},
}, {
	name: "golangci-lint", plugin: "golangci-lint", glob: "**/*.go",
	release: binding{key: "funlen", options: `{"lines":60,"statements":40}`},
	another: "lines: 500", same: "lines: 60", kept: `{"lines":500,"statements":40}`, built: `"lines":\s*500\b`,
	source: "a.go", text: "package main\n",
	own: ".gragas/presets/golangci-lint/project.yml", atInit: true,
	// this file is gragas's own to read, so no line of it takes the placed file
	config: func(_ bool, rule string) string {
		if rule == "" {
			return "{}\n"
		}
		return "linters:\n  settings:\n    funlen:\n      " + rule + "\n"
	},
}}

// jsonConfig is an rc file that takes the placed file once wired and holds the rule.
func jsonConfig(wired bool, placed, rule string) string {
	var fields []string
	if wired {
		fields = append(fields, `"extends":["`+placed+`"]`)
	}
	if rule != "" {
		fields = append(fields, `"rules":{`+rule+`}`)
	}
	return "{" + strings.Join(fields, ",") + "}\n"
}

// TestAWeakerLineIsKeptWithItsNumber. Risk: a project whose own file gives a rule of the release another number is
// offered no way to keep it, the number it keeps is not the one the pin records or the placed file holds, or check
// still finds the rule once the project's own line is gone. The second row of each case is the control: with the
// release's own number nothing is offered and the pin gets no change.
//
// Windows has no network block, and gragas runs an npm tool's print of the placed files behind one alone. There both
// rows of those tools, on the default settings, want nothing offered, no change and the tool named as left out with
// the reason.
//
// It does not claim that value is offered for a number that already stands in a file gragas placed, which is no line of
// the project's, nor for a line that covers only some of the files the rule holds in, which is not the same setting.
func TestAWeakerLineIsKeptWithItsNumber(t *testing.T) {
	for _, c := range keptCases {
		for name, own := range map[string]string{"another number": c.another, "the release's number": c.same} {
			t.Run(c.name+", "+name, func(t *testing.T) { keeps(t, c, own, own == c.another) })
		}
	}
}

// keeps makes the project the way a user does, answers value where gragas asks, and reads the pin, the placed file
// and check. offered says whether the project's number differs from the release's.
func keeps(t *testing.T, c keeping, own string, offered bool) {
	onHostedRunner(t)
	leftOut := c.script != "" && onWindows
	if leftOut {
		offered = false
	}
	bundleDir := bundle(t, c.plugin)
	manifest := readManifest(t, bundleDir)
	tool, _ := manifest["tool"].(string)
	version, _ := manifest["version"].(string)
	targets, _ := manifest["targets"].([]any)
	wiring, _ := manifest["wiring"].(map[string]any)
	install, _ := wiring["install"].([]any)
	if tool == "" || version == "" || len(targets) == 0 || len(install) == 0 {
		t.Fatalf("the manifest of %s names no tool, version, target or install line", c.plugin)
	}
	abs, err := filepath.Abs(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	p := project{name: c.name, plugin: c.plugin, glob: c.glob, ownLines: true, bound: []binding{c.release}}
	made, err := released(p, tool, fmtTarget(targets[0]), abs, c.plugin+"@"+version, manifest)
	if err != nil {
		t.Fatal(err)
	}

	dir, home := owned(t), owned(t)
	files := map[string]string{
		"go.mod":  "module example.invalid/project\n\ngo 1.25\n",
		"main.go": "package main\n\nfunc main() {}\n",
		c.source:  c.text,
		c.own:     c.config(false, own),
	}
	if c.script != "" {
		files["package.json"] = `{"name":"example","private":true,"type":"module"}` + "\n"
		files[".gitignore"] = "node_modules/\n"
	}
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	run(t, dir, nil, "git", "init", "--quiet")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(freshHome(home), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GRAGAS_BASE_REF=base", "COLUMNS=10000")
	env = append(env, toolEnv(t, c, bundleDir, dir, tool, install)...)
	bin := gragas(t)
	commit := func() {
		t.Helper()
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", "the project")
		run(t, dir, env, "git", "branch", "--force", "base")
	}
	commit()

	var said string
	var code int
	answers := []reply{
		{"enter leaves it as it is)", "value"},
		{"why, in one sentence?", "kept for the test"},
		{"apply? (--apply", "y"},
	}
	if c.atInit {
		p.initAt = func(words []string) {
			// golangci-lint's init asks first whether to add the built file at the root too
			said, code = atTerminal(t, dir, env, bin, append([]reply{{"(y/N)", "n"}}, answers...), words...)
		}
		pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)
	} else {
		// the next step is named by the init that follows the approval: the plan before it compares nothing
		p.initAt = func(words []string) {
			said, code = try(dir, env, bin, append(words, "--apply")...)
		}
		pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)
		next := "type gragas upgrade: it runs " + tool + " and records your lines that are weaker than a rule"
		if after := strings.Join(strings.Fields(said), " "); code != 0 || !strings.Contains(after, next) {
			t.Fatalf("init ended %d and, after the approval, does not say %q\n%s", code, next, after)
		}
		write(t, filepath.Join(dir, c.own), c.config(true, own))
		commit()
		said, code = atTerminal(t, dir, env, bin, answers, "upgrade")
	}
	asked := strings.Contains(said, "keeping this value for good")
	if asked != offered || code != 0 {
		t.Fatalf("gragas ended %d and offered value: %v, want %v\n%s", code, asked, offered, said)
	}
	changes := pinChanges(t, dir)
	if leftOut {
		// the words between the two differ from one gragas to the next
		left := "Tools left out of the record of your weaker lines " + tool + ": " + tool + " did not print the placed files: " +
			"the scratch folder for " + tool + " could not be made:"
		const why = "the sandbox setting is not netblock"
		_, after, there := strings.Cut(strings.Join(strings.Fields(said), " "), left)
		if !there || !strings.Contains(after, why) {
			t.Errorf("gragas does not say %q and after it %q\n%s", left, why, said)
		}
	}
	if !asked {
		if len(changes) != 0 {
			t.Fatalf("the pin records a change nobody answered for: %v\n%s", changes, said)
		}
		return
	}
	if len(changes) != 1 || changes[0].Rule != "go.errors.1" || !sameValue(t, string(changes[0].Value), c.kept) {
		t.Fatalf("the pin's change is %+v, want go.errors.1 with %s\n%s", changes, c.kept, said)
	}

	// gragas says to take the project's own line out, and check holds the rule from there.
	write(t, filepath.Join(dir, c.own), c.config(true, ""))
	commit()
	built, err := os.ReadFile(filepath.Join(dir, ".gragas", "presets", tool, fmtTarget(manifest["build"].(map[string]any)["names"].([]any)[0])))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(c.built).Match(built) {
		t.Errorf("the placed file does not hold the project's number\n%s", built)
	}
	out := checked(t, dir, env, bin, tool)
	if msg, there := out.notChecked[tool]; there {
		t.Errorf("check did not check %s: %s\n%s", tool, msg, out.text)
	}
	for _, finding := range out.findings {
		if strings.Contains(finding, `"kind":"tool-config"`) && strings.Contains(finding, `"rule":"go.errors.1"`) {
			t.Errorf("check still finds the rule: %s", finding)
		}
	}
	// No finding shows nothing unless check read the project's config: no row of not checked, above, and for a config
	// of the tool's own the row that says the rule is covered. gragas's own file for golangci-lint has no such row.
	if c.atInit {
		return
	}
	var doc struct {
		Own []struct{ Key, Word string } `json:"own"`
	}
	if err := json.NewDecoder(strings.NewReader(out.text)).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(doc.Own, func(o struct{ Key, Word string }) bool { return o.Key == "go.errors.1" && o.Word == "covered" }) {
		t.Errorf("check does not say it read the rule as covered\n%s", out.text)
	}
}

// toolEnv is what gragas needs to run the case's tool, installed outside the project; an npm tool's project gets its
// own packages too, by the manifest's install line.
func toolEnv(t *testing.T, c keeping, bundleDir, dir, tool string, install []any) []string {
	t.Helper()
	if c.script == "" {
		program, err := programs[c.plugin]()
		if err != nil {
			t.Fatal(err)
		}
		return []string{"GRAGAS_CONFIG=" + settingsFile(t, bundleDir, program, sandboxOf(read))}
	}
	var line []string
	for _, word := range install {
		line = append(line, fmtTarget(word))
	}
	run(t, dir, childEnv(), line[0], append(line[1:], "--ignore-scripts", "--before="+c.before, "--no-audit", "--no-fund")...)
	i := slices.IndexFunc(line, func(word string) bool { return strings.HasPrefix(word, tool+"@") })
	if i < 0 {
		t.Fatalf("the install line of %s names no version of %s: %v", c.plugin, tool, line)
	}
	sandbox := sandboxOf(read)
	if onWindows {
		// the default, as a person who wrote no setting has it
		sandbox = ""
	}
	return []string{"GRAGAS_CONFIG=" + npmSettings(t, line[i], c.script, sandbox, c.before),
		// as for every tool that runs on node here: ownNode says why
		"PATH=" + ownNode(t) + string(os.PathListSeparator) + os.Getenv("PATH")}
}

// fmtTarget is a word of a manifest.
func fmtTarget(word any) string {
	text, _ := word.(string)
	return text
}

type change struct {
	Rule  string          `json:"rule"`
	Value json.RawMessage `json:"value"`
}

func pinChanges(t *testing.T, dir string) []change {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pin struct {
		Change []change `json:"change"`
	}
	if err := json.Unmarshal(data, &pin); err != nil {
		t.Fatal(err)
	}
	return pin.Change
}

func sameValue(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := errors.Join(json.Unmarshal([]byte(a), &x), json.Unmarshal([]byte(b), &y)); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

// reply is what is typed once the words of a question are on the screen.
type reply struct{ when, say string }

// questionWait is the most a question, or the end after the last one, is waited for: under the job's own limit, so a
// question no reply knows is red with the screen.
const questionWait = time.Minute

// atTerminal runs gragas at a terminal and types each reply once its question shows. It gives what the screen showed
// and how gragas ended.
func atTerminal(t *testing.T, dir string, env []string, bin string, replies []reply, words ...string) (string, int) {
	t.Helper()
	// GitHub sets CI, freshHome hands it on, and gragas asks nothing where it is set: empty for this run alone, which is a
	// person at a terminal.
	env = append(slices.Clip(env), "TERM=xterm-256color", "CI=")
	p, err := startPty(t.Context(), dir, env, bin, words...)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ended := make(chan int, 1)
	go func() { ended <- p.Wait() }()
	shown := func() string { return p.Scrollback() + "\n" + p.Screen() }
	// the screen breaks a long line anywhere, so the words are looked for with no white space
	squash := func(s string) string { return strings.Join(strings.Fields(s), "") }
	next := func() int {
		screen := squash(shown())
		return slices.IndexFunc(replies, func(r reply) bool { return strings.Contains(screen, squash(r.when)) })
	}
	for {
		if _, asked := p.WaitFor(questionWait, func(string, time.Duration) bool { return next() >= 0 }); !asked {
			break
		}
		i := next()
		if err := p.Send(replies[i].say + "\r"); err != nil {
			t.Fatal(err)
		}
		replies = slices.Delete(slices.Clone(replies), i, i+1)
	}
	select {
	case code := <-ended:
		return shown(), code
	case <-time.After(time.Second):
		t.Fatalf("gragas did not end, and asked nothing a reply knows, in %s\n%s", questionWait, shown())
		return "", 0
	}
}
