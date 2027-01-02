package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func format() wire.BuildEntry {
	return wire.BuildEntry{Key: entry, Target: "source", Severity: wire.SeverityError, Rules: []string{"code.format.1"}, Files: []string{}, Exempt: []string{}}
}

func buildRequest(own string, entries ...wire.BuildEntry) wire.BuildRequest {
	req := wire.BuildRequest{ToolVersion: "3.9.10", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: append([]wire.BuildEntry{}, entries...)}}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/prettier"}
	if own != "" {
		req.Own = []wire.File{file("project.json", own)}
	}
	return req
}

func built(t *testing.T, req wire.BuildRequest) map[string]string {
	t.Helper()
	got, err := Prettier{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range got.Files {
		out[f.Path] = f.Text
	}
	return out
}

// TestBuild: the built file is the project's own options, and empty of any other.
func TestBuild(t *testing.T) {
	if got := built(t, buildRequest("", format())); !reflect.DeepEqual(got, map[string]string{scriptName: script, presetName: "{}\n"}) {
		t.Errorf("no options of its own: %q", got)
	}
	own := `{"$schema": "x", "tabWidth": 4, "overrides": [{"files": ["*.json", "*.yml"], "excludeFiles": "a.json", "options": {"tabWidth": 2}}]}`
	text := built(t, buildRequest(own, format()))[presetName]
	var want, have map[string]any
	if err := json.Unmarshal([]byte(own), &want); err != nil {
		t.Fatal(err)
	}
	delete(want, "$schema")
	if err := json.Unmarshal([]byte(text), &have); err != nil {
		t.Fatal(err)
	}
	delete(have, "$schema")
	if !reflect.DeepEqual(have, want) {
		t.Errorf("built %s, want the options of project.json", text)
	}
	// The plan and the run take the built file, bare and where gragas places it.
	for _, at := range []string{presetName, presetAt} {
		if _, err := readConfig(conf(at, text)); err != nil {
			t.Errorf("the built file at %s: %v", at, err)
		}
	}
	if _, err := readConfig(conf("sub/"+presetName, "{}")); err == nil {
		t.Error("a prettier.json below the root is not refused")
	}
	off := format()
	off.Off = true
	for name, req := range map[string]wire.BuildRequest{"no entry": buildRequest(""), "off": buildRequest("", off)} {
		got := built(t, req)
		if len(got) != 1 || got[shownName] == "" {
			t.Errorf("%s: %q, want %s alone", name, got, shownName)
		}
	}
}

// TestBuildRefuses: project.json is held to the served keys and to patterns with no slash, and an entry to what it is.
func TestBuildRefuses(t *testing.T) {
	over := func(files, excluded string) string {
		return `{"overrides": [{"files": ` + files + `, "excludeFiles": ` + excluded + `, "options": {"tabWidth": 2}}]}`
	}
	for own, says := range map[string]string{
		`{"requirePragma": true}`:            "requirePragma",
		`{"plugins": ["x"]}`:                 "plugins",
		`[]`:                                 "not one JSON object",
		over(`"**/*.json"`, `"a"`):           `write "*.json"`,
		over(`["*.ts", "**/*.yml"]`, `"a"`):  `write "*.yml"`,
		over(`"*.ts"`, `"**/a.ts"`):          `excludeFiles "**/a.ts" holds a slash`,
		over(`"src/*.ts"`, `"a"`):            `files "src/*.ts" holds a slash`,
		over(`"**/src/*.ts"`, `"a"`):         `files "**/src/*.ts" holds a slash`,
		over(`"*.ts"`, `["b.ts", "./a.ts"]`): "holds a slash",
	} {
		_, err := Prettier{}.Build(buildRequest(own, format()))
		if err == nil || !strings.Contains(strings.ReplaceAll(err.Error(), `\"`, `"`), says) {
			t.Errorf("%s: %v, want %q", own, err, says)
		}
	}
	// A pattern with a path after **/ has no bare name that says the same, so none is offered.
	if _, err := (Prettier{}).Build(buildRequest(over(`"**/src/*.ts"`, `"a"`), format())); err == nil || strings.Contains(err.Error(), "write ") {
		t.Errorf("a way out is offered: %v", err)
	}
	for name, change := range map[string]func(*wire.BuildEntry){
		"another key": func(e *wire.BuildEntry) { e.Key = "semi" },
		"options":     func(e *wire.BuildEntry) { e.Options = wire.Value(`{"semi": false}`) },
		"a value":     func(e *wire.BuildEntry) { e.Value = wire.Value(`1`) },
	} {
		e := format()
		change(&e)
		if _, err := (Prettier{}).Build(buildRequest("", e)); err == nil {
			t.Errorf("%s is not refused", name)
		}
	}
}

// TestBuildRefusesTwoOwnFiles: the project's own lines are one file.
func TestBuildRefusesTwoOwnFiles(t *testing.T) {
	req := buildRequest(`{"semi": false}`, format())
	req.Own = append(req.Own, req.Own[0])
	if _, err := (Prettier{}).Build(req); err == nil || !strings.Contains(err.Error(), "one file") {
		t.Errorf("two files of the project's own: %v", err)
	}
}

// TestBuildNotDone: what the one built file cannot carry is listed.
func TestBuildNotDone(t *testing.T) {
	e := format()
	e.Severity, e.Files, e.Exempt = wire.SeverityWarning, []string{"a"}, []string{"b"}
	req := buildRequest("", e)
	req.Packages = append(req.Packages, wire.BuildPackage{Folder: "web", Tags: []string{}, Entries: []wire.BuildEntry{}})
	req.LeftOut = []wire.RuleLeftOut{{Rule: "code.format.1", Folders: []string{"gen"}}}
	req.Level = []wire.RuleLevel{{Rule: "code.format.1", Level: wire.SetReport, Folders: []string{}}}
	req.Changed = []wire.RuleChange{{Rule: "code.format.1", Key: entry, Target: "source", Value: wire.Value("1"), Folders: []string{}}}
	got, err := Prettier{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	var what []string
	for _, n := range got.NotDone {
		what = append(what, n.What+" "+strings.Join(n.Folders, ","))
	}
	want := []string{"level-warn ", "files ", "exempt ", "leave-out-folder gen", "level-report ", "exempt web", "change "}
	if !slices.Equal(what, want) {
		t.Errorf("not_done %q, want %q", what, want)
	}
}

// TestCompare: the two options that leave something unlooked at are named, in project.json and in the built file.
func TestCompare(t *testing.T) {
	own := "{\n \"endOfLine\": \"auto\",\n \"semi\": false,\n \"overrides\": [{\"files\": \"*.ts\", \"options\": {\n  \"embeddedLanguageFormatting\": \"off\"}}]\n}\n"
	req := wire.CompareRequest{ToolVersion: "3.9.10", Packages: buildRequest("", format()).Packages,
		Own: []wire.File{file("project.json", own)}, Built: []wire.File{file(presetName, own), file(shownName, "{}")}}
	got, err := Prettier{}.Compare(req)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range got.Lines {
		lines = append(lines, l.File+" "+string(l.Theirs)+" "+l.Rule)
		if l.Line != 2 && l.Line != 5 || l.Verdict != wire.VerdictWeaker || l.Looser == nil || !*l.Looser {
			t.Errorf("line %+v", l)
		}
	}
	want := []string{`project.json "endOfLine auto" code.format.1`, `project.json "embeddedLanguageFormatting off" code.format.1`}
	if !slices.Equal(lines, want) || len(got.Missing) != 0 || len(got.Unread) != 0 {
		t.Errorf("lines %q missing %v unread %v", lines, got.Missing, got.Unread)
	}
	req.Own = []wire.File{}
	if got, err = (Prettier{}).Compare(req); err != nil || len(got.Missing) != 1 {
		t.Errorf("the built file alone: %+v %v", got, err)
	}
	trial := format()
	trial.Trial = true
	onTrial := wire.CompareRequest{ToolVersion: "3.9.10", Packages: buildRequest("", trial).Packages,
		Own: []wire.File{file("project.json", own)}, Built: []wire.File{}}
	if got, err = (Prettier{}).Compare(onTrial); err != nil || len(got.Lines) == 0 || string(got.Lines[0].Ours) != `"warning"` {
		t.Errorf("a rule on trial: %+v %v", got, err)
	}
	req.Own, req.Built = []wire.File{file("project.json", `{"semi": false, "endOfLine": "lf"}`)}, []wire.File{}
	if got, err = (Prettier{}).Compare(req); err != nil || len(got.Lines) != 0 || len(got.Unread) != 0 {
		t.Errorf("a choice of style is named: %+v %v", got, err)
	}
	req.Own = []wire.File{file("project.json", `{"plugins": ["x"]}`)}
	if got, err = (Prettier{}).Compare(req); err != nil || len(got.Lines) != 0 || len(got.Unread) != 1 {
		t.Errorf("a file that is not the served keys: %+v %v", got, err)
	}
}
