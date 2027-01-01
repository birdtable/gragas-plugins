package configs_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// wiringLine is one line init prints, as its document holds it.
type wiringLine struct {
	Kind  string `json:"kind"`
	Tool  string `json:"tool"`
	Text  string `json:"text"`
	Place struct {
		How        string `json:"how"`
		File       string `json:"file"`
		At         string `json:"at"`
		Executable bool   `json:"executable"`
	} `json:"place"`
}

// TestTheLinesOfInitRunEachPackagesOwnConfig. Risk: a type error in a package is green in CI, since the line for the
// root's tsconfig.json never reads it, and a rule the project left out comes back in the run at report.
func TestTheLinesOfInitRunEachPackagesOwnConfig(t *testing.T) {
	onHostedRunner(t)
	p := project{
		name: "tsc with packages", plugin: "tsc", met: "strict", missed: "noImplicitReturns",
		bound: []binding{{key: "strict", value: "true"}, {key: "noImplicitReturns", value: "true"}},
		files: map[string]string{
			"package.json": `{"name":"example","private":true,"workspaces":["web","lib"]}` + "\n",
			// the root takes in one file of its own, and no package's
			"tsconfig.json": `{"files":["one.ts"]}` + "\n",
			// a path of this function returns nothing, which noImplicitReturns alone reports
			"one.ts":            "export function sign(n: number) {\n  if (n > 0) {\n    return 1;\n  }\n}\n",
			"web/package.json":  `{"name":"web","private":true}` + "\n",
			"web/tsconfig.json": `{"compilerOptions":{"noEmit":true},"files":["index.ts"]}` + "\n",
			"web/index.ts":      "export const web = 1;\n",
			"lib/package.json":  `{"name":"lib","private":true}` + "\n",
			"lib/tsconfig.json": `{"compilerOptions":{"noEmit":true},"files":["index.ts"]}` + "\n",
			"lib/index.ts":      "export const lib = 1;\n",
		},
	}
	bundleDir := bundle(t, p.plugin)
	manifest := readManifest(t, bundleDir)
	version, _ := manifest["version"].(string)
	abs, err := filepath.Abs(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	made, err := released(p, "tsc", "source", abs, p.plugin+"@"+version, manifest)
	if err != nil {
		t.Fatal(err)
	}

	dir, home := owned(t), owned(t)
	for name, text := range p.files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	write(t, filepath.Join(dir, ".gitignore"), "node_modules/\n")
	run(t, dir, nil, "git", "init", "--quiet")
	bin := gragas(t)
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	settings := settingsFile(t, bundleDir, "", "none")
	env := append(freshHome(home), "GRAGAS_GIT="+git, "GRAGAS_BASE_REF=base", "COLUMNS=10000",
		"GRAGAS_CONFIG="+settings,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")

	words := []string{"init", "--kind", "project", "--rulebook", "example", "--from", made.from, "--version", made.version, "--tags", "part:go"}
	approveRelease(t, dir, env, bin, made, words)
	// The compiler is installed before init writes, as its version is what the built file is made for.
	wiring, _ := manifest["wiring"].(map[string]any)
	install := []string{}
	for _, word := range wiring["install"].([]any) {
		install = append(install, word.(string))
	}
	run(t, dir, env, install[0], install[1:]...)
	var lines []wiringLine
	member(t, document(t, dir, env, bin, append(words, "--json")...), "lines", &lines)
	run(t, dir, env, bin, append(words, "--apply")...)
	run(t, dir, env, bin, "fetch", "--apply")

	// What init prints for the project and for tsc is followed to the letter. A hook line and gragas's own CI steps call
	// gragas by name, which is on no PATH here, and the workflow below has a check of its own. The line that runs tsc by
	// hand is one of the CI's, run below once the rule is waived. The env line names the base ref, which env has above.
	outside, tools := owned(t), map[string]string{}
	var ci []string
	for _, l := range lines {
		t.Logf("init prints %s %s, %s %s: %s", l.Kind, l.Tool, l.Place.How, l.Place.File, l.Text)
		if l.Kind == "hook" || l.Kind == "run" || l.Kind == "env" || l.Kind == "ci" && l.Tool != "tsc" {
			continue
		}
		text := filledIn(t, l.Text, outside)
		switch {
		case l.Kind == "ci":
			ci = append(ci, text)
		case l.Place.How == "command":
			run(t, dir, env, "bash", "-c", text)
		// the entry of a tools file for the program installed outside the project
		case l.Kind == "install" && l.Place.How == "entry" && l.Place.File == "":
			key, program, ok := strings.Cut(text, ": ")
			if !ok {
				t.Fatalf("no entry of a tools file in %q", text)
			}
			tools[key] = program
			file := filepath.Join(outside, "tools.json")
			writeJSON(t, file, map[string]any{"version": 1, "tools": tools})
			writeJSON(t, settings, map[string]any{"version": 1, "sandbox": "none", "tools": file})
		case (l.Place.How == "value" || l.Place.How == "entry") && l.Place.File != "":
			setAt(t, filepath.Join(dir, filepath.FromSlash(l.Place.File)), l.Place.At, text, l.Place.How == "entry")
		case l.Place.How == "line" && l.Place.File != "":
			addLine(t, filepath.Join(dir, filepath.FromSlash(l.Place.File)), text)
		default:
			t.Errorf("init prints a line this test does not follow: %s, %s: %s", l.Kind, l.Place.How, text)
		}
	}
	const libLine = "node_modules/.bin/tsc --noEmit -p lib/tsconfig.json"
	for _, want := range []string{"node_modules/.bin/tsc --noEmit", "node_modules/.bin/tsc --noEmit -p web/tsconfig.json", libLine} {
		if !slices.Contains(ci, want) {
			t.Fatalf("init prints no CI line %q, but %q", want, ci)
		}
	}
	workflow := "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n      - run: " +
		strings.Join(install, " ") + "\n"
	for _, line := range ci {
		workflow += "      - run: " + line + "\n"
	}
	write(t, filepath.Join(dir, ".github", "workflows", "ci.yml"), workflow)

	// Every rule at report, and noImplicitReturns waived for the whole project.
	pin := filepath.Join(dir, ".gragas", "pin.json")
	var held map[string]any
	data, err := os.ReadFile(pin)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &held); err != nil {
		t.Fatal(err)
	}
	held["level"] = []any{map[string]any{"for": "all", "is": "report"}}
	writeJSON(t, pin, held)
	run(t, dir, env, bin, "waive", "go.errors.2", "--path", ".", "--reason", "the case leaves it out", "--waiver-owner", "team-a",
		"--expiry", time.Now().AddDate(0, 1, 0).Format(time.DateOnly), "--apply")
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the project")
	run(t, dir, env, "git", "branch", "--force", "base")

	for _, line := range ci {
		if out, code := try(dir, env, "bash", "-c", line); code != 0 {
			t.Errorf("%q ends %d on the project as it stands\n%s", line, code, out)
		}
	}

	doc := document(t, dir, env, bin, "check", "--json")
	var shown []string
	member(t, doc, "run_shown", &shown)
	var rows []struct {
		Msg string `json:"msg"`
	}
	member(t, doc, "not_checked", &rows)
	for _, row := range rows {
		if strings.Contains(row.Msg, "on lib/tsconfig.json") {
			t.Errorf("check says that lib's config is not run: %s", row.Msg)
		}
	}
	if len(shown) != 1 {
		t.Fatalf("check names %d second lines, want one: %q", len(shown), shown)
	}
	second := filledIn(t, strings.TrimPrefix(shown[0], "tsc: "), outside)
	out, code := try(dir, env, "bash", "-c", second)
	if code != 0 || strings.Contains(out, "TS7030") {
		t.Errorf("%q ends %d and must not report the rule left out\n%s", second, code, out)
	}

	write(t, filepath.Join(dir, "lib", "index.ts"), "export const lib: number = \"one\";\n")
	out, code = try(dir, env, "bash", "-c", libLine)
	if code == 0 || !strings.Contains(out, "lib/index.ts") || !strings.Contains(out, "TS2322") {
		t.Errorf("%q ends %d on a type error planted in lib, want it red at lib/index.ts\n%s", libLine, code, out)
	}
}

// filledIn is text with outside in place of the folder init leaves a person to pick. A part in angle brackets that is
// left ends the test, so no shell reads it.
func filledIn(t *testing.T, text, outside string) string {
	t.Helper()
	text = strings.ReplaceAll(text, "<folder-outside-the-project>", outside)
	if regexp.MustCompile(`<[^<>]+>`).MatchString(text) {
		t.Fatalf("init prints a line with a part left to fill in: %s", text)
	}
	return text
}

// document is the JSON document a run of name writes, whatever it ends on.
func document(t *testing.T, dir string, env []string, name string, args ...string) any {
	t.Helper()
	stdout, stderr, _ := output(t, dir, env, name, args...)
	var doc any
	if err := json.Unmarshal(stdout, &doc); err != nil {
		t.Fatalf("%s %s gave no JSON document: %v\n%s%s", name, strings.Join(args, " "), err, stdout, stderr)
	}
	return doc
}

// member puts the member key of the first object of doc that holds one into into.
func member(t *testing.T, doc any, key string, into any) {
	t.Helper()
	held, ok := find(doc, key)
	if !ok {
		t.Fatalf("the document holds no %s: %v", key, doc)
	}
	data, err := json.Marshal(held[key])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatal(err)
	}
}

// setAt sets the member at, one name below the root, of the JSON file at path to value, or adds value to the list there.
func setAt(t *testing.T, path, at, value string, entry bool) {
	t.Helper()
	name, ok := strings.CutPrefix(at, "/")
	if !ok || strings.Contains(name, "/") {
		t.Fatalf("init prints a place this test does not follow: %s of %s", at, path)
	}
	held := map[string]any{}
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &held)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if entry {
		list, _ := held[name].([]any)
		held[name] = append(list, value)
	} else {
		held[name] = value
	}
	writeJSON(t, path, held)
}

// addLine adds text to the file at path, as its last line.
func addLine(t *testing.T, path, text string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	write(t, path, string(data)+text+"\n")
}
