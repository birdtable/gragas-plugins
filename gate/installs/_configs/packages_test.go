package configs_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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
			// what makes a folder a package of the project
			"web/.gragas/manifest.json": `{"format":1,"parts":["go"]}` + "\n",
			"lib/.gragas/manifest.json": `{"format":1,"parts":["go"]}` + "\n",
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
	// check reads a tsconfig only behind the network block. Windows has none, so there this test claims nothing of
	// what check reads in the packages' configs.
	sandbox := sandboxOf(read)
	settings := settingsFile(t, bundleDir, "", sandbox)
	env := append(freshHome(home), "GRAGAS_GIT="+git, "GRAGAS_BASE_REF=base", "COLUMNS=10000",
		"GRAGAS_CONFIG="+settings,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	if !onWindows {
		env = append(env, "PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	// The packages are looked for among the files git tracks, so the project is committed before init reads it.
	commit := func(msg string) {
		t.Helper()
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", msg)
		run(t, dir, env, "git", "branch", "--force", "base")
	}
	commit("the project")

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

	// What init prints for the project and for tsc is followed to the letter. The line that runs tsc by hand is one of
	// the CI's, run below once the rule is waived.
	// with slashes, as bash reads a backslash of a Windows path as its own sign
	outside, tools := filepath.ToSlash(owned(t)), map[string]string{}
	var ci []string
	for _, l := range lines {
		t.Logf("init prints %s %s, %s %s: %s", l.Kind, l.Tool, l.Place.How, l.Place.File, l.Text)
		to, text := followedAs(l, outside)
		switch to {
		case skipped:
		case toCI:
			ci = append(ci, text)
		case toShell:
			if out, code := try(dir, env, "bash", "-c", text); code != 0 {
				t.Errorf("%q ends %d\n%s", text, code, out)
			}
		case toWords:
			words, _ := programWords(text)
			if out, code := try(dir, env, words[0], words[1:]...); code != 0 {
				t.Errorf("%q ends %d\n%s", text, code, out)
			}
		case toTools:
			key, program, ok := strings.Cut(text, ": ")
			if !ok {
				t.Errorf("no entry of a tools file in %q", text)
				continue
			}
			tools[key] = program
			file := filepath.Join(outside, "tools.json")
			writeJSON(t, file, map[string]any{"version": 1, "tools": tools})
			writeJSON(t, settings, map[string]any{"version": 1, "sandbox": sandbox, "tools": file})
		case toConfig:
			setAt(t, filepath.Join(dir, filepath.FromSlash(l.Place.File)), l.Place.At, text, l.Place.How == "entry")
		case toFile:
			addLine(t, filepath.Join(dir, filepath.FromSlash(l.Place.File)), text)
		case unfilled:
			t.Errorf("init prints a line with a part left to fill in: %s", text)
		default:
			t.Errorf("init prints a line this test does not follow: %s, %s: %s", l.Kind, l.Place.How, text)
		}
	}
	const libLine = "node_modules/.bin/tsc --noEmit -p lib/tsconfig.json"
	for _, want := range []string{"node_modules/.bin/tsc --noEmit", "node_modules/.bin/tsc --noEmit -p web/tsconfig.json", libLine} {
		if !slices.Contains(ci, want) {
			t.Errorf("init prints no CI line %q, but %q", want, ci)
		}
	}
	ciRuns := func(lines []string) {
		t.Helper()
		workflow := "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n      - run: " +
			strings.Join(install, " ") + "\n"
		for _, line := range lines {
			workflow += "      - run: " + line + "\n"
		}
		write(t, filepath.Join(dir, ".github", "workflows", "ci.yml"), workflow)
	}
	ciRuns(ci)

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
	commit("the rule waived")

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
	t.Logf("check shows %q", shown)
	for _, row := range rows {
		t.Logf("check says not checked: %s", row.Msg)
		// A config check did not read has no entries, and no row about lib could come of it.
		if !onWindows && strings.Contains(row.Msg, "tsc rules were not checked") {
			t.Errorf("check read no config of tsc: %s", row.Msg)
		}
		if strings.Contains(row.Msg, "on lib/tsconfig.json") {
			t.Errorf("check says that lib's config is not run: %s", row.Msg)
		}
	}
	// tsc's build answers one second file for each package with a rule at report: the root, web and lib.
	if len(shown) != 3 {
		t.Errorf("check names %d second lines, want one a package: %q", len(shown), shown)
	}
	for _, line := range shown {
		second, whole := filledIn(strings.TrimPrefix(line, "tsc: "), outside)
		if !whole {
			t.Errorf("check names a line with a part left to fill in: %s", second)
			continue
		}
		if out, code := try(dir, env, "bash", "-c", second); code != 0 || strings.Contains(out, "TS7030") {
			t.Errorf("%q ends %d and must not report the rule left out\n%s", second, code, out)
		}
	}

	// The control for "no row on lib's config": with lib's line out of the workflow, check has that row.
	if !onWindows {
		ciRuns(slices.DeleteFunc(slices.Clone(ci), func(line string) bool { return line == libLine }))
		commit("lib's line left out")
		var without []struct {
			Msg string `json:"msg"`
		}
		member(t, document(t, dir, env, bin, "check", "--json"), "not_checked", &without)
		const row = "no command was found that runs tsc on lib/tsconfig.json"
		said := ""
		for _, r := range without {
			said += r.Msg + "\n"
		}
		if !strings.Contains(said, row) {
			t.Errorf("with no CI line for lib, check has no row %q\n%s", row, said)
		}
	}

	write(t, filepath.Join(dir, "lib", "index.ts"), "export const lib: number = \"one\";\n")
	out, code := try(dir, env, "bash", "-c", libLine)
	if code == 0 || !strings.Contains(out, "lib/index.ts") || !strings.Contains(out, "TS2322") {
		t.Errorf("%q ends %d on a type error planted in lib, want it red at lib/index.ts\n%s", libLine, code, out)
	}
}

// where a printed line goes.
const (
	skipped  = "skipped"
	toCI     = "ci"
	toShell  = "shell"
	toWords  = "program and words"
	toTools  = "tools file"
	toConfig = "config"
	toFile   = "file"
	unfilled = "unfilled"
	unknown  = "unknown"
)

// followedAs says where l goes and with what text. A hook line and gragas's own CI steps call gragas by name, which is
// on no PATH here, and the test's workflow has a check of its own. The env line names the base ref, which the test sets.
// A line for a file goes in as printed; any other is run or set, so outside stands in it for the folder init leaves a
// person to pick.
func followedAs(l wiringLine, outside string) (to, text string) {
	if l.Kind == "hook" || l.Kind == "run" || l.Kind == "env" || l.Kind == "ci" && l.Tool != "tsc" {
		return skipped, l.Text
	}
	switch {
	case l.Kind == "ci":
		to = toCI
	case l.Place.How == "command":
		to = toShell
	case l.Kind == "install" && l.Place.How == "entry" && l.Place.File == "":
		to = toTools
	case (l.Place.How == "value" || l.Place.How == "entry") && l.Place.File != "":
		to = toConfig
	case l.Place.How == "line" && l.Place.File != "":
		to = toFile
	default:
		to = unknown
	}
	// a line for a file, and one the test has no way to follow, stand as printed
	if to == toFile || to == unknown {
		return to, l.Text
	}
	text, whole := filledIn(l.Text, outside)
	if !whole {
		return unfilled, text
	}
	if to == toShell && strings.HasPrefix(text, inWords) {
		if _, ok := programWords(text); !ok {
			return unknown, text
		}
		return toWords, text
	}
	return to, text
}

// inWords begins the sentence gragas prints for a command where the shell has no safe line for its program.
const inWords = "run the program "

// programWords is the program and its words out of that sentence, each word as %q writes it, and whether text is the
// whole of such a sentence.
func programWords(text string) (words []string, ok bool) {
	rest, starts := strings.CutPrefix(text, inWords)
	rest, ends := strings.CutSuffix(rest, " (the program, then its words), by hand")
	if !starts || !ends {
		return nil, false
	}
	for {
		quoted, err := strconv.QuotedPrefix(rest)
		if err != nil {
			return nil, false
		}
		word, err := strconv.Unquote(quoted)
		if err != nil {
			return nil, false
		}
		words = append(words, word)
		if rest = rest[len(quoted):]; rest == "" {
			return words, true
		}
		if rest, ok = strings.CutPrefix(rest, " "); !ok {
			return nil, false
		}
	}
}

// filledIn is text with outside in place of the folder init leaves a person to pick, and whether no part in angle
// brackets is left.
func filledIn(text, outside string) (string, bool) {
	text = strings.ReplaceAll(text, "<folder-outside-the-project>", outside)
	return text, !regexp.MustCompile(`<[^<>]+>`).MatchString(text)
}

// TestEachPrintedLineGoesWhereItsPlaceSays. Risk: a line with a part left to fill in reaches a shell, or a line of
// prose for a file stops the test of init's lines.
func TestEachPrintedLineGoesWhereItsPlaceSays(t *testing.T) {
	const pointer = "`gragas explain <id>` explains one rule."
	line := func(kind, tool, how, file, text string) wiringLine {
		l := wiringLine{Kind: kind, Tool: tool, Text: text}
		l.Place.How, l.Place.File = how, file
		return l
	}
	const folder = "<folder-outside-the-project>"
	for _, c := range []struct {
		line     wiringLine
		to, text string
	}{
		{line("import", "tsc", "value", "tsconfig.json", "./built.json"), toConfig, "./built.json"},
		{line("install", "tsc", "command", "", "npm install --prefix "+folder+"/tsc typescript@6.0.3"), toShell, "npm install --prefix /o/tsc typescript@6.0.3"},
		{line("install", "tsc", "command", "", `run the program "npm" "--prefix" "`+folder+`/t s" "a\"b" (the program, then its words), by hand`), toWords, `run the program "npm" "--prefix" "/o/t s" "a\"b" (the program, then its words), by hand`},
		{line("install", "tsc", "command", "", `run the program "npm" install (the program, then its words), by hand`), unknown, `run the program "npm" install (the program, then its words), by hand`},
		{line("install", "tsc", "entry", "", "tsc@6.0.3: "+folder+"/tsc/bin/tsc"), toTools, "tsc@6.0.3: /o/tsc/bin/tsc"},
		{line("run", "tsc", "command", "", "node_modules/.bin/tsc --noEmit"), skipped, "node_modules/.bin/tsc --noEmit"},
		{line("ci", "tsc", "entry", ".github/workflows/gragas.yml", "node_modules/.bin/tsc --noEmit"), toCI, "node_modules/.bin/tsc --noEmit"},
		{line("ci", "", "entry", ".github/workflows/gragas.yml", "gragas check --ci"), skipped, "gragas check --ci"},
		{line("hook", "", "head", ".git/hooks/pre-push", "set -eu"), skipped, "set -eu"},
		{line("env", "", "command", "", "set GRAGAS_BASE_REF"), skipped, "set GRAGAS_BASE_REF"},
		{line("pointer", "", "line", "AGENTS.md", pointer), toFile, pointer},
		{line("install", "tsc", "command", "", "npm install <a package>"), unfilled, "npm install <a package>"},
		{line("import", "tsc", "exported", "eslint.config.js", "...built,"), unknown, "...built,"},
	} {
		if to, text := followedAs(c.line, "/o"); to != c.to || text != c.text {
			t.Errorf("%s %s %q goes to %s as %q, want %s as %q", c.line.Kind, c.line.Place.How, c.line.Text, to, text, c.to, c.text)
		}
	}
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
