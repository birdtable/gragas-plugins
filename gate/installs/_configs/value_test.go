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

	"github.com/birdtable/go-console/pty"
)

// keeping is a project whose own file gives a rule of the release another number.
type keeping struct {
	name, plugin string
	// key is the rule's entry in the tool, glob the files the release's rule holds in and release the options the
	// release gives it.
	key, glob, release string
	// script is the tool's program in its npm package.
	script string
	// source is a file of the project the rule holds in.
	source, text string
	// own is the project's config file, and config its text: before init with no line that takes the placed file, and
	// after it with that line. rule is the project's own line for the options given, "" for none.
	own    string
	config func(wired bool, rule string) string
}

var keptCases = []keeping{{
	name: "html-validate", plugin: "html-validate", key: "long-title", glob: "**/*.html", release: `{"maxlength":70}`,
	script: "html-validate/bin/html-validate.mjs",
	source: "index.html",
	text:   "<!doctype html>\n<html lang=\"en\"><head><title>A page</title></head><body></body></html>\n",
	own:    ".htmlvalidate.json",
	config: func(wired bool, rule string) string {
		var fields []string
		if wired {
			fields = append(fields, `"extends":["./.gragas/presets/html-validate/.htmlvalidate.mjs"]`)
		}
		if rule != "" {
			fields = append(fields, `"rules":{"long-title":["error",`+rule+`]}`)
		}
		return "{" + strings.Join(fields, ",") + "}\n"
	},
}}

// TestAWeakerLineIsKeptWithItsNumber. Risk: a project whose own file gives a rule of the release another number is
// offered no way to keep it, the number it keeps is not the one the pin records or the placed file holds, or check
// still finds the rule once the project's own line is gone. The second row of each case is the control: with the
// release's own number nothing is offered and the pin gets no change.
//
// It does not claim that value is offered for a number that already stands in a file gragas placed, which is no line of
// the project's, nor for a line that covers only some of the files the rule holds in, which is not the same setting.
func TestAWeakerLineIsKeptWithItsNumber(t *testing.T) {
	for _, c := range keptCases {
		for name, own := range map[string]string{"another number": `{"maxlength":90}`, "the release's number": c.release} {
			t.Run(c.name+", "+name, func(t *testing.T) { keeps(t, c, own, own != c.release) })
		}
	}
}

// keeps makes the project the way a user does, answers value where upgrade asks, and reads the pin, the placed file
// and check. offered says whether the project's number differs from the release's.
func keeps(t *testing.T, c keeping, own string, offered bool) {
	onHostedRunner(t)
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
	p := project{name: c.name, plugin: c.plugin, glob: c.glob, ownLines: true, bound: []binding{{key: c.key, options: c.release}}}
	made, err := released(p, tool, fmtTarget(targets[0]), abs, c.plugin+"@"+version, manifest)
	if err != nil {
		t.Fatal(err)
	}

	dir, home := owned(t), owned(t)
	for name, text := range map[string]string{
		"go.mod":       "module example.invalid/project\n\ngo 1.25\n",
		"main.go":      "package main\n\nfunc main() {}\n",
		"package.json": `{"name":"example","private":true,"type":"module"}` + "\n",
		".gitignore":   "node_modules/\n",
		c.source:       c.text,
		c.own:          c.config(false, own),
	} {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	run(t, dir, nil, "git", "init", "--quiet")
	// The project's own packages, by the manifest's install line, and the tool outside the project, which is the one
	// gragas runs.
	var line []string
	for _, word := range install {
		line = append(line, fmtTarget(word))
	}
	run(t, dir, childEnv(), line[0], append(line[1:], "--ignore-scripts", "--before=2026-12-01", "--no-audit", "--no-fund")...)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(freshHome(home), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GRAGAS_CONFIG="+npmSettings(t, line[len(line)-1], c.script, sandboxOf(read)),
		"GRAGAS_BASE_REF=base", "COLUMNS=10000",
		// as for every tool that runs on node here: ownNode says why
		"PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	bin := gragas(t)
	commit := func() {
		t.Helper()
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", "the project")
		run(t, dir, env, "git", "branch", "--force", "base")
	}
	commit()

	plan := strings.Join(strings.Fields(pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)), " ")
	if next := "type gragas upgrade: it runs " + tool + " and records your lines that are weaker than a rule"; !strings.Contains(plan, next) {
		t.Fatalf("init's plan does not say %q\n%s", next, plan)
	}
	write(t, filepath.Join(dir, c.own), c.config(true, own))
	commit()

	said, code, terminal := atTerminal(t, dir, env, bin, []reply{
		{"enter leaves it as it is)", "value"},
		{"why, in one sentence?", "kept for the test"},
		{"apply? (--apply", "y"},
	}, "upgrade")
	// Where this system gives no terminal, there is nobody to ask, and nothing may be recorded for them.
	asked := strings.Contains(said, "keeping this value for good")
	if asked != (offered && terminal) || (terminal && code != 0) {
		t.Fatalf("upgrade ended %d and offered value: %v, want %v\n%s", code, asked, offered && terminal, said)
	}
	changes := pinChanges(t, dir)
	if !asked {
		if len(changes) != 0 {
			t.Fatalf("the pin records a change nobody answered for: %v\n%s", changes, said)
		}
		return
	}
	if len(changes) != 1 || changes[0].Rule != "go.errors.1" || !sameValue(t, string(changes[0].Value), own) {
		t.Fatalf("the pin's change is %+v, want go.errors.1 with %s\n%s", changes, own, said)
	}

	// upgrade says to take the project's own line out, and check holds the rule from there.
	write(t, filepath.Join(dir, c.own), c.config(true, ""))
	commit()
	built, err := os.ReadFile(filepath.Join(dir, ".gragas", "presets", tool, fmtTarget(manifest["build"].(map[string]any)["names"].([]any)[0])))
	if err != nil {
		t.Fatal(err)
	}
	if number := regexp.MustCompile(`"maxlength":\s*90\b`); !number.Match(built) {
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
	// No finding shows nothing unless check read the project's config.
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

var colours = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// atTerminal runs gragas with a terminal as its input and output and types each reply once its question shows. It
// gives what the screen showed, how gragas ended and whether the system gave a terminal: on Windows it gives none, and
// gragas runs with nobody to ask. A question no reply knows is waited on until the test's own time limit.
func atTerminal(t *testing.T, dir string, env []string, bin string, replies []reply, words ...string) (string, int, bool) {
	t.Helper()
	master, slave, err := pty.Open()
	if errors.Is(err, errors.ErrUnsupported) {
		said, code := try(dir, env, bin, words...)
		return said, code, false
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Close() }()
	cmd := exec.CommandContext(t.Context(), bin, words...)
	cmd.Dir, cmd.Env = dir, env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	err = cmd.Start()
	// the program holds its own end: once it ends, reading ours ends too
	if closed := slave.Close(); err != nil || closed != nil {
		t.Fatal(errors.Join(err, closed))
	}
	var screen strings.Builder
	seen, buf := 0, make([]byte, 4096)
	for {
		n, err := master.Read(buf)
		screen.Write(buf[:n])
		shown := strings.Join(strings.Fields(colours.ReplaceAllString(screen.String()[seen:], "")), " ")
		if i := slices.IndexFunc(replies, func(r reply) bool { return strings.Contains(shown, r.when) }); i >= 0 {
			if _, err := master.WriteString(replies[i].say + "\r"); err != nil {
				t.Fatal(err)
			}
			replies, seen = slices.Delete(slices.Clone(replies), i, i+1), screen.Len()
		}
		if err != nil {
			break
		}
	}
	var exit *exec.ExitError
	if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return colours.ReplaceAllString(screen.String(), ""), cmd.ProcessState.ExitCode(), true
}
