package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// scriptOver runs the built script over the files, all tracked, with a stand-in for Conftest that prints the last file
// it was handed. Links are made before git adds them.
func scriptOver(t *testing.T, files, links map[string]string, after func(dir string), ours ...scripted) (dir, out, said string, err error) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	if err := os.WriteFile(filepath.Join(stub, program), []byte("#!/bin/sh\nfor n; do last=$n; done\nprintf '%s\\n' \"$last\" >where\ncat \"$last\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, to := range links {
		if err := os.Symlink(to, filepath.Join(dir, name)); err != nil {
			t.Skipf("no links here: %v", err)
		}
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"-c", "core.autocrlf=false", "add", "-A"}} {
		cmd := exec.Command(git, args...)
		cmd.Dir, cmd.Env = dir, env
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v\n%s", args, err, o)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, builtScript), []byte(script("made by us", ours)), 0o600); err != nil {
		t.Fatal(err)
	}
	if after != nil {
		after(dir)
	}
	cmd := exec.Command(sh, builtScript)
	cmd.Dir, cmd.Env = dir, env
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	return dir, stdout.String(), stderr.String(), err
}

var allLines = scripted{name: "a", patterns: []string{"*.txt"}, lines: true}

// TestTheScriptWritesTheDocumentTheProofWrites holds the script's text of each file to the plugin's, byte for byte.
func TestTheScriptWritesTheDocumentTheProofWrites(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"backslash.txt": "RUN a \\\n  b \\",
		"quote.txt":     "say \"no\"\tor\x01\x1f\x7f\n",
		"crlf.txt":      "a\r\nb\r\n",
		"bare cr.txt":   "a\rb\n",
		"noend.txt":     "last",
		"empty.txt":     "",
		"one.txt":       "\n",
		"blank.txt":     "\n\n  x  \n\n",
		"é.txt":         "h\u00e9 \u2192 \U0001F600 \ufeff \ufffd\n",
		"latin.txt":     "caf\xe9 \xc3 \xe2\x86 \xed\xa0\x80 \xc0\xaf \xf5\x80\x80\x80\n",
		"nul.txt":       "a\x00b",
		"nulend.txt":    "a\x00\nb",
		"long.txt":      strings.Repeat("x\"y\u00e9", 2000) + "\n" + strings.Repeat("z", 100000),
		// Long lines are cut in parts, which must not cut a character: these fall at every byte of one.
		"cuts2.txt": "a" + strings.Repeat("\u00e9", 9000),
		"cuts3.txt": strings.Repeat("\u2192", 7001),
		"cuts4.txt": "ab" + strings.Repeat("\U0001F600", 5003),
		"stray.txt": strings.Repeat("\x80", 9001) + "\u00e9" + strings.Repeat("\xbf", 7),
	}
	links := map[string]string{"to.txt": "quote.txt", "tonul.txt": "nulend.txt"}
	dir, out, said, err := scriptOver(t, files, links, nil, allLines)
	if err != nil {
		t.Fatalf("%v\n%s", err, said)
	}
	var held []wire.File
	for name, text := range files {
		held = append(held, file(name, text))
	}
	held = append(held, file("to.txt", files["quote.txt"]), file("tonul.txt", files["nulend.txt"]))
	want := string(textOf(held))
	if out != want {
		got, wanted := strings.Split(out, "\n"), strings.Split(want, "\n")
		for i := range min(len(got), len(wanted)) {
			if got[i] != wanted[i] {
				t.Fatalf("line %d: %.300q, want %.300q", i, got[i], wanted[i])
			}
		}
		t.Fatalf("%d lines, want %d\n%s", len(got), len(wanted), said)
	}
	for _, line := range []string{
		`{"path":"./backslash.txt","contents":"RUN a \\\n  b \\"},`,
		`{"path":"./crlf.txt","contents":"a\r\nb\r\n"},`,
		`{"path":"./nul.txt","binary":true},`,
		`{"path":"./tonul.txt","binary":true},`,
		`{"path":"./quote.txt","contents":"say \"no\"\tor\u0001\u001f` + "\x7f" + `\n"},`,
	} {
		if !strings.Contains(want, line) {
			t.Errorf("no %q in the document", line)
		}
	}
	if !strings.Contains(want, `"./latin.txt","not_utf8":true,`) || !strings.Contains(said, "./latin.txt: holds bytes that are not UTF-8") || strings.Count(said, "not UTF-8") != 2 {
		t.Errorf("bytes that are not UTF-8: %q", said)
	}
	where, err := os.ReadFile(filepath.Join(dir, "where"))
	if err != nil {
		t.Fatal(err)
	}
	at := strings.TrimSpace(string(where))
	if _, err := os.Stat(at); filepath.Base(at) != textName || !os.IsNotExist(err) {
		t.Errorf("the document %q is left behind: %v", at, err)
	}
}

// Parsed files and files read by their lines go to one run, each list on its own.
func TestTheScriptEndsRedOnTextItCannotRead(t *testing.T) {
	t.Parallel()
	parsed := scripted{name: "b", patterns: []string{"*.yml"}}
	gone := func(dir string) { _ = os.Remove(filepath.Join(dir, "a.txt")) }
	for name, c := range map[string]struct {
		files, links map[string]string
		after        func(string)
		why          string
	}{
		"both kinds":      {files: map[string]string{"a.txt": "x\n", "a.yml": "a: 1\n"}},
		"no file of text": {files: map[string]string{"a.yml": "a: 1\n"}, why: "names no file of the policies that read lines"},
		"a file gone":     {files: map[string]string{"a.txt": "x\n", "a.yml": "a: 1\n"}, after: gone, why: "a.txt"},
		"a link to none":  {files: map[string]string{"a.yml": "a: 1\n"}, links: map[string]string{"a.txt": "nowhere"}, why: "a.txt"},
	} {
		_, out, said, err := scriptOver(t, c.files, c.links, c.after, allLines, parsed)
		if c.why == "" {
			if err != nil || !strings.Contains(out, `{"path":"./a.txt","contents":"x\n"}`) {
				t.Errorf("%s: %v, %q, %q", name, err, out, said)
			}
			continue
		}
		if err == nil || out != "" || !strings.Contains(said, c.why) {
			t.Errorf("%s: %v, %q, %q, want %q and no run", name, err, out, said, c.why)
		}
	}
}

// The day and the document of the text go to one run, from one folder.
func TestTheScriptHandsTextBesideWhatItMakes(t *testing.T) {
	t.Parallel()
	both := scripted{name: "a", patterns: []string{"*.txt"}, lines: true, today: true}
	_, out, said, err := scriptOver(t, map[string]string{"a.txt": "x\n"}, nil, nil, both)
	if err != nil || !strings.Contains(out, `{"path":"./a.txt","contents":"x\n"}`) {
		t.Errorf("%v, %q, %q", err, out, said)
	}
	text := script("", []scripted{both})
	if strings.Count(text, ownFolder) != 1 || !strings.HasSuffix(text, ` "$lists/today.json" "$lists/`+textName+`"`+"\n") {
		t.Errorf("the script: %s", text)
	}
}

// A proof reads its files in a round of their own, places the document, and a finding names the file of the document.
func TestAProofOfAPolicyThatReadsLines(t *testing.T) {
	const rego = "package gragas.words\n\ndeny contains msg if {\n\tmsg := \"x\"\n}\n"
	e := ruled("words", map[string]string{"rego": rego, "read": "lines"}, "r")
	res, err := buildOf(wire.BuildRequest{}, e)
	if err != nil {
		t.Fatal(err)
	}
	var policyText, scriptText string
	for _, f := range res.Files {
		switch f.Path {
		case "words.rego":
			policyText = f.Text
		case builtScript:
			scriptText = f.Text
		}
	}
	if !strings.Contains(policyText, `"read":"lines"`) || !strings.Contains(scriptText, textName) {
		t.Fatalf("the built files: %q %q", policyText, scriptText)
	}
	if _, err := buildOf(wire.BuildRequest{}, ruled("words", map[string]string{"rego": rego, "read": "bytes"}, "r")); err == nil {
		t.Error("another word: no refusal")
	}
	fixtures := []string{"b.sql", "a.yml", "today.json"}
	have := []wire.Result{read(0, 0, file(presetsDir+"/words.rego", policyText))}
	plan := func(round int) wire.PlanResponse {
		got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(nil, have...), For: wire.ForRun, Target: "config", Round: round, Fixtures: fixtures})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	reads := plan(1)
	if reads.Final || len(reads.Steps) != 3 || reads.Steps[0].Read.Glob != "b.sql" {
		t.Fatalf("%+v", reads)
	}
	have = append(have, read(1, 0, file("b.sql", "drop;\n")), read(1, 1, file("a.yml", "a: 1\n")), read(1, 2, file("today.json", "{}")))
	run := plan(2)
	if !run.Final || len(run.Steps) != 1 {
		t.Fatalf("%+v", run)
	}
	argv, place := run.Steps[0].Run.Argv, run.Steps[0].Run.Place
	if end := slices.Index(argv, "--"); !slices.Equal(argv[end+1:], []string{"{scratch}/today.json", "{scratch}/" + placedDocument}) {
		t.Errorf("the files: %v", argv[end+1:])
	}
	want := "[\n{\"path\":\"./a.yml\",\"contents\":\"a: 1\\n\"},\n{\"path\":\"./b.sql\",\"contents\":\"drop;\\n\"}\n]\n"
	if len(place) != 3 || place[2].Path != placedDocument || place[2].Data.Text() != want {
		t.Errorf("placed: %+v", place)
	}
	ours := []built{{name: "words", severity: wire.SeverityError, lines: true}}
	runs := []wire.Result{ran(`[{"filename":"Combined","namespace":"gragas.words","successes":0,"failures":[{"msg":"bad","metadata":{"file":"./b.sql"}}]}]`)}
	got, why := rulebookFindings(ours, runs, "/s", fixtures)
	if why != "" || len(got) != 1 || got[0].Path != "b.sql" {
		t.Errorf("%+v, %q", got, why)
	}
}

// GNU mktemp answers a relative TMPDIR with a relative folder, and no policy's pattern takes a path in one.
func TestTheScriptEndsRedOnAFolderNamedFromNoRoot(t *testing.T) {
	for _, answer := range []string{"rel", "D:x"} {
		sh, err := exec.LookPath("sh")
		if err != nil {
			t.Fatal(err)
		}
		stub, dir := t.TempDir(), t.TempDir()
		for name, text := range map[string]string{"mktemp": "#!/bin/sh\necho '" + answer + "'\n", program: "#!/bin/sh\necho ran\n"} {
			if err := os.WriteFile(filepath.Join(stub, name), []byte(text), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, builtScript), []byte(script("made by us", []scripted{{name: "a", patterns: []string{"*.yml"}, today: true}})), 0o600); err != nil {
			t.Fatal(err)
		}
		env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"))
		cmd := exec.Command("git", "init", "--quiet")
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if err := os.WriteFile(filepath.Join(dir, "a.yml"), []byte("a: 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd = exec.Command("git", "add", "a.yml")
		cmd.Dir, cmd.Env = dir, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		cmd = exec.Command(sh, builtScript)
		cmd.Dir, cmd.Env = dir, env
		out, err := cmd.CombinedOutput()
		if err == nil || strings.Contains(string(out), "ran\n") || !strings.Contains(string(out), "set TMPDIR") {
			t.Errorf("%s: %v: %q", answer, err, out)
		}
	}
}
