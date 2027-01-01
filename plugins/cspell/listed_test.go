package main

import (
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
	for _, setting := range []string{`"ignoreWords":["ACME"]`, `"flagWords":["!acme"]`, `"ignorePaths":["core/**"]`, `"ignoreRegExpList":["a.me"]`} {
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
		"// cspell:ignoreRegExp a.me",
	}, "\n"))
	cmd := exec.Command(node, bin, placed, file)
	cmd.Dir = root
	got, err := cmd.CombinedOutput()
	if want := "1 true\n2 true\n3 true\n4 true\n8 true\n"; err != nil || string(got) != want {
		t.Errorf("the reporter said %q (%v), want %q", got, err, want)
	}
}
