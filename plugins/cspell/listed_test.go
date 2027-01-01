package main

import (
	"encoding/json"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func list(name, options string, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: listedPrefix + name, Target: "source",
		Severity: wire.SeverityError, Options: wire.Value(options), Rules: rules}}
}

var twoLists = []wire.BuildEntry{
	list("core", `{"files":["core/**/*.go"],"words":["acme","acme-cloud"]}`, "r.1"),
	list("names", `{"files":["**/*.go"],"words":["globex"]}`, "r.2"),
}

// builtOf is the built file of the entries.
func builtOf(t *testing.T, e ...wire.BuildEntry) string {
	t.Helper()
	return built(t, wire.BuildRequest{Packages: rootOf(e...)}).Files[0].Text
}

func TestListsAreBuilt(t *testing.T) {
	text := builtOf(t, twoLists...)
	keys, err := parseJSONC(text)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := listedIn(keys["overrides"])
	if !ok || keys["globRoot"] != listedRoot || len(got) != 2 || got[0].Name != "core" || got[1].Name != "names" {
		t.Errorf("the built file is %s", text)
	}
	// A folder that asks what the root does not is told.
	res := built(t, wire.BuildRequest{Packages: []wire.BuildPackage{
		{Folder: "", Entries: twoLists[:1]}, {Folder: "web", Entries: twoLists[1:]}}})
	if !slices.ContainsFunc(res.NotDone, func(n wire.NotDone) bool { return n.Rule == "r.2" && slices.Equal(n.Folders, []string{"web"}) }) {
		t.Errorf("the folder's list is not named: %+v", res.NotDone)
	}
}

func TestAListCspellCannotHoldIsRefused(t *testing.T) {
	for _, options := range []string{
		`{"files":["**/*.go"],"words":["user service"]}`,
		`{"files":["**/*.go"],"words":["!acme"]}`,
		`{"files":["*.go"],"words":["acme"]}`,
		`{"files":["../x/*.go"],"words":["acme"]}`,
		`{"files":["**/*.go"],"words":[]}`,
		`{"words":["acme"]}`,
		`{"files":["src/{a,{b,c}}/*.go"],"words":["acme"]}`,
	} {
		if _, err := sharedFile("", []wire.PresetEntry{list("core", options, "r.1").PresetEntry}); err == nil {
			t.Errorf("%s is written", options)
		}
	}
}

// listedConfig is a project's config that imports the built file, as the request holds the two.
func listedConfig(t *testing.T) []wire.Config {
	t.Helper()
	main := wire.Bytes{Data: []byte(`{"import":["./` + builtPath + `"]}`)}
	shared := wire.Bytes{Data: []byte(builtOf(t, twoLists...))}
	return []wire.Config{{Path: "cspell.json", Data: &main}, {Path: builtPath, Data: &shared}}
}

func TestListsAreEntries(t *testing.T) {
	s, err := readConfig(listedConfig(t))
	if err != nil || len(s.lists) != 2 {
		t.Fatalf("%+v %v", s.lists, err)
	}
	exit, out := 0, wire.Bytes{Data: []byte(`{"issues":[],"result":{"files":0}}`)}
	res, err := Cspell{}.Entries(wire.EntriesRequest{Target: "source", Gathered: wire.Gathered{Config: listedConfig(t),
		Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &out}}}})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, e := range res.Entries {
		keys = append(keys, e.Key)
	}
	if !slices.Equal(keys, []string{"language", "flagWords/core", "flagWords/names"}) || res.Entries[0].Options != nil {
		t.Errorf("the entries are %q, the language's options %s", keys, res.Entries[0].Options)
	}
	// Overrides of the project's own stay refused.
	own := wire.Bytes{Data: []byte(`{"globRoot":"../../..","overrides":[{"id":"x","filename":["**/*.go"],"flagWords":["!acme"]}]}`)}
	if _, err := readConfig([]wire.Config{{Path: "cspell.json", Data: &own}}); err == nil {
		t.Error("the project's own overrides are read")
	}
}

func TestAListedWordNamesItsRule(t *testing.T) {
	report := `{"result":{"files":3},"issues":[
		{"text":"Acme","uri":"core/a.go","row":1,"col":1,"isFlagged":true},
		{"text":"globex","uri":"core/a.go","row":2,"col":1,"isFlagged":true},
		{"text":"teh","uri":"core/a.go","row":3,"col":1},
		{"text":"","uri":"core/a.go","row":4,"col":4,"hides":true},
		{"text":"","uri":"web/b.ts","row":1,"col":4,"hides":true}]}`
	exit, out := 1, wire.Bytes{Data: []byte(report)}
	res, err := Cspell{}.Findings(wire.FindingsRequest{Fixtures: []string{"core/a.go", "web/b.ts", "web/c.ts"},
		Gathered: wire.Gathered{Config: listedConfig(t), Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &out}}}})
	if err != nil || !res.Ran {
		t.Fatalf("%+v %v", res, err)
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.Path+" "+f.Key+" "+string(rune('0'+f.Line)))
	}
	want := []string{"core/a.go flagWords/core 1", "core/a.go flagWords/names 2", "core/a.go language 3",
		"core/a.go flagWords/core 4", "core/a.go flagWords/names 4"}
	if !slices.Equal(got, want) {
		t.Errorf("the findings are\n%q, want\n%q", got, want)
	}
}

func TestCompareSaysAListedWordIsTakenOut(t *testing.T) {
	mine := builtOf(t, twoLists...)
	for _, setting := range []string{`"ignoreWords":["ACME"]`, `"flagWords":["!acme"]`, `"ignorePaths":["core/**"]`, `"ignoreRegExpList":["a.me"]`,
		`"enabledLanguageIds":["markdown"]`, `"enabledFileTypes":{"go":false}`, `"enableFiletypes":["!go"]`, `"maxFileSize":1`,
		`"maxDuplicateProblems":0`} {
		res, err := Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(twoLists[0]),
			Built: []wire.File{own(builtPath, mine)}, Own: []wire.File{own("cspell.json", `{"import":["./`+builtPath+`"],`+setting+`}`)}})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(res.Lines, func(l wire.CompareLine) bool { return l.Rule == "r.1" && l.Verdict == wire.VerdictWeaker }) {
			t.Errorf("%s: no line says the rule is weaker: %+v", setting, res.Lines)
		}
		if len(res.Missing) != 0 {
			t.Errorf("the built file gives the list, and %+v is missing", res.Missing)
		}
	}
	// A built file that names no reporter gives no list: a comment would hide a word there.
	bare := strings.Replace(mine, `"reporters"`, `"unread"`, 1)
	gone, err := Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(twoLists[0]), Built: []wire.File{own(builtPath, bare)}})
	if err != nil || len(gone.Missing) != 1 {
		t.Errorf("with no reporter, missing is %+v (%v), want r.1", gone.Missing, err)
	}
	res, err := Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(twoLists...), Built: []wire.File{own(builtPath, builtOf(t, twoLists[0]))}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 1 || res.Missing[0].Rule != "r.2" {
		t.Errorf("missing is %+v, want r.2 alone", res.Missing)
	}
}

// TestTheReporterNamesAHidingComment runs the placed reporter with a stand-in for cspell, which says a file is done.
func TestTheReporterNamesAHidingComment(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "node_modules", "@cspell", "cspell-json-reporter")
	write(t, filepath.Join(dir, "package.json"), `{"type": "module", "exports": {".": {"import": "./index.js"}}}`)
	write(t, filepath.Join(dir, "index.js"), "export const getReporter = () => ({ issue: (i) => console.log(i.row, i.hides) });\n")
	bin := filepath.Join(root, "node_modules", "cspell", "bin.mjs")
	write(t, bin, "import { pathToFileURL } from 'node:url';\n"+
		"const { getReporter } = await import(pathToFileURL(process.argv[2]).href);\n"+
		"getReporter().progress({ type: 'ProgressFileComplete', filename: process.argv[3] });\n")
	placed := filepath.Join(root, reporterName)
	write(t, placed, string(reporter))
	file := filepath.Join(root, "a.go")
	write(t, file, strings.Join([]string{
		"// cspell:disable", "// cSpell: ignore acme", "// spell-checker:ignoreWords acme", "// spellchecker::disable-next",
		"<!-- cspell:disable-next-line --> <!-- gragas waiver w1 -->", "// cspell:words acme", "// disable",
		"// cspell:ignoreRegExp a.me", "// cspell:include_RegExp /x/", "// cspell:include_Reg_Exp /x/", "// cspell:flag !acme",
		"// cspell:forbid-words acme", "// cspell:flagWords x !acme", "// cspell-checker: disable", "// cspellchecker:disable",
		"// cspell:ignore acme cspell:disable-next-line gragas waiver", "// cspell:disable-next-line gragas waiver cspell:disable",
		"// cspell:disable-next-line cspell:words gragas waiver", "// cspell:", " disable",
	}, "\n"))
	cmd := exec.Command(node, bin, placed, file)
	cmd.Dir = root
	got, err := cmd.CombinedOutput()
	if want := "1 true\n2 true\n3 true\n4 true\n8 true\n9 true\n10 true\n11 true\n13 true\n14 true\n15 true\n16 true\n17 true\n18 true\n19 true\n"; err != nil || string(got) != want {
		t.Errorf("the reporter said %q (%v), want %q", got, err, want)
	}
}

func TestABuildSaysWhereAListWillNotHold(t *testing.T) {
	off := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: entryKey, Target: "source", Off: true, Rules: []string{"r.9"}}}
	broken := []wire.File{own("cspell.json", "{")}
	for name, req := range map[string]wire.BuildRequest{
		"no import line":      {Packages: rootOf(twoLists[0]), Own: broken},
		"the language is off": {Packages: rootOf(off, twoLists[0])},
	} {
		res := built(t, req)
		if !slices.ContainsFunc(res.NotDone, func(n wire.NotDone) bool { return n.Rule == "r.1" }) {
			t.Errorf("%s: the list is not named: %+v", name, res.NotDone)
		}
	}
}

// gragas reads a release's built file by its name alone.
func TestABuiltFileIsReadByItsName(t *testing.T) {
	data := wire.Bytes{Data: []byte(builtOf(t, twoLists...))}
	s, err := readConfig([]wire.Config{{Path: presetName, Data: &data}})
	if err != nil || len(s.lists) != 2 {
		t.Errorf("%+v %v", s.lists, err)
	}
}

func TestAPlanPlacesTheReporterBesideTheBuiltFile(t *testing.T) {
	res, err := Cspell{}.Plan(wire.PlanRequest{Target: "source", Config: listedConfig(t), Fixtures: []string{"core/a.go"}})
	if err != nil {
		t.Fatal(err)
	}
	run := res.Steps[len(res.Steps)-1].Run
	if !slices.ContainsFunc(run.Place, func(f wire.File) bool { return f.Path == ".gragas/presets/cspell/gragas-reporter.mjs" }) {
		t.Errorf("the run places %d files, none beside the built file", len(run.Place))
	}
}

// TestAProjectsOwnRunIsRedOnAHidingComment runs the built reporter as the built file names it, with a stand-in for
// cspell: a plain run, with no reporter on its command line.
func TestAProjectsOwnRunIsRedOnAHidingComment(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	out := built(t, wire.BuildRequest{Mark: "# m", Packages: rootOf(twoLists...)})
	i := slices.IndexFunc(out.Files, func(f wire.BuiltFile) bool { return f.Path == "gragas-reporter.mjs" })
	if i < 0 || !strings.HasPrefix(out.Files[i].Text, "// # m\n") {
		t.Fatalf("no marked reporter is built: %d files", len(out.Files))
	}
	keys, err := parseJSONC(out.Files[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	named, err := json.Marshal(keys["reporters"])
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	placed := filepath.Join(root, ".gragas", "presets", "cspell", "gragas-reporter.mjs")
	write(t, placed, out.Files[i].Text)
	bin := filepath.Join(root, "bin.mjs")
	write(t, bin, "import { pathToFileURL } from 'node:url';\n"+
		"const { getReporter } = await import(pathToFileURL(process.argv[2]).href);\n"+
		"const reporter = await getReporter(JSON.parse(process.argv[3])[1][1]);\n"+
		"reporter.progress({ type: 'ProgressFileComplete', filename: process.argv[4] });\n")
	for file, red := range map[string]bool{"core/deep/a.go": true, "web/a.go": true, "web/a.ts": false} {
		write(t, filepath.Join(root, file), "// cspell:disable\n")
		cmd := exec.Command(node, bin, placed, string(named), filepath.Join(root, file))
		got, err := cmd.CombinedOutput()
		said := strings.Contains(string(got), file+":1:4 - a cspell comment hides words")
		if (err != nil) != red || said != red {
			t.Errorf("%s: the run said %q (%v), red wanted: %t", file, got, err, red)
		}
	}
}
