package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key, rule, value, options string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError,
		Value: json.RawMessage(value), Options: json.RawMessage(options), Rules: []string{rule}}}
}

func circular(rule string) wire.BuildEntry {
	return entry("no-circular", rule, `{"circular":true}`, `{"path":"^src"}`)
}

func buildOf(entries ...wire.BuildEntry) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "18.9.0", VersionFrom: "manifest", Mark: "m", Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Entries: entries}}}
}

func built(t *testing.T, req wire.BuildRequest) wire.BuildResponse {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// TestBuildLine: the line makes the config dependency-cruiser finds extend the built file, by a path.
func TestBuildLine(t *testing.T) {
	for _, c := range []struct {
		own  []wire.File
		file string
	}{
		{nil, ".dependency-cruiser.json"},
		{[]wire.File{ownFile(".dependency-cruiser.js", "module.exports = {};\n")}, ".dependency-cruiser.js"},
	} {
		req := buildOf(circular("r.1"))
		req.Own = c.own
		resp := built(t, req)
		want := wire.AddLine{File: c.file, At: "/extends", Form: wire.FormList, Target: "./.gragas/presets/dependency-cruiser/.dependency-cruiser.json"}
		if len(resp.Lines) != 1 || resp.Lines[0] != want {
			t.Errorf("lines %+v, want %+v", resp.Lines, want)
		}
	}
}

func ownFile(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

// TestBuildRefusal: an entry with no from or no to, one read from a config with options, and two that state one rule
// otherwise are refused where they stand.
func TestBuildRefusal(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		entries  []wire.BuildEntry
		at, says string
	}{
		{[]wire.BuildEntry{entry("no-circular", "r.1", ``, `{"path":"."}`)}, "/packages/0/entries/0/value", "no value"},
		{[]wire.BuildEntry{entry("no-circular", "r.1", `{"circular":true}`, `{"config.options":{},"path":"."}`)}, "/packages/0/entries/0/options", "config.options"},
		{[]wire.BuildEntry{entry("no-circular", "r.2", `{"circular":true}`, `{"path":"^lib"}`), circular("r.1")}, "/packages/0/entries/0", "r.2"},
	} {
		_, err := p.Build(buildOf(c.entries...))
		var refused *wire.Error
		if !errors.As(err, &refused) || refused.Path != c.at || !strings.Contains(refused.Message, c.says) {
			t.Errorf("%v, want a refusal at %s naming %s", err, c.at, c.says)
		}
	}
}

// TestBuildLevels: a rule at warning is written at warn, one left out or at report is not written, and what only some
// folders ask is named as not done.
func TestBuildLevels(t *testing.T) {
	req := buildOf(circular("r.1"))
	req.Level = []wire.RuleLevel{{Rule: "r.1", Level: wire.SetWarn}}
	if resp := built(t, req); !strings.Contains(resp.Files[0].Text, `"severity": "warn"`) || len(resp.NotDone) != 0 {
		t.Errorf("warn: %s %+v", resp.Files[0].Text, resp.NotDone)
	}
	req.Level = []wire.RuleLevel{{Rule: "r.1", Level: wire.SetReport}}
	if resp := built(t, req); strings.Contains(resp.Files[0].Text, "no-circular") || len(resp.Files) != 2 {
		t.Errorf("report: %+v", resp.Files)
	}
	req.Level = nil
	req.LeftOut = []wire.RuleLeftOut{{Rule: "r.1", Folders: []string{"web"}}}
	if resp := built(t, req); !strings.Contains(resp.Files[0].Text, "no-circular") || len(resp.NotDone) != 1 {
		t.Errorf("left out in a folder: %+v %+v", resp.Files, resp.NotDone)
	}
}

// TestCompare: a lower severity is weaker, a rule of the project's own is extra, another from is not compared, an option
// that narrows what is cruised is not judged, and a rule the built file does not hold is missing.
func TestCompare(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	req := buildOf(circular("r.1"))
	text := built(t, req).Files[0].Text
	for _, c := range []struct {
		built, own, verdict string
		missing, unread     int
	}{
		{text, `{"extends": "./.gragas/presets/dependency-cruiser/.dependency-cruiser.json"}`, "", 0, 0},
		{text, `{"forbidden": [{"name": "no-circular", "severity": "info"}]}`, "weaker", 0, 0},
		{text, `{"forbidden": [{"name": "no-circular", "severity": "error"}]}`, "covered", 0, 0},
		{text, `{"forbidden": [{"name": "mine", "from": {}, "to": {}}]}`, "extra", 0, 0},
		{text, `{"forbidden": [{"name": "no-circular", "from": {"path": "^lib"}}]}`, "", 0, 1},
		{`// m` + "\n" + `{"forbidden": []}`, `{}`, "", 1, 0},
		{text, `{"extends": "dependency-cruiser/configs/recommended"}`, "", 0, 1},
		{text, `{"options": {"exclude": ".*"}}`, "", 0, 1},
		{text, `{"options": {"includeOnly": "^nowhere"}}`, "", 0, 1},
		{text, `{"options": {"doNotFollow": {"path": "node_modules"}, "exclude": null}}`, "", 0, 0},
		{text, `{"options": {"focus": "^nowhere"}}`, "", 0, 1},
		{text, `{"options": {"moduleSystems": ["amd"]}}`, "", 0, 1},
		{text, `{"options": {"madeUp": true}}`, "", 0, 1},
		{text, `{"options": {"doNotFollow": {"path": ["node_modules", "^src"]}}}`, "", 0, 1},
		{text, `{"options": {"doNotFollow": {"path": "node_modules", "dependencyTypes": ["npm-dev"]}}}`, "", 0, 1},
		{text, `{"options": {"doNotFollow": "node_modules", "reporterOptions": {}, "moduleSystems": ["tsd", "es6", "cjs", "amd"]}}`, "", 0, 0},
		{text, `{"options": {"tsPreCompilationDeps": true}}`, "", 0, 0},
		{text, `{"options": {"tsPreCompilationDeps": false}}`, "", 0, 1},
	} {
		resp, err := p.Compare(wire.CompareRequest{ToolVersion: "18.9.0", Packages: req.Packages,
			Built: []wire.File{ownFile(".gragas/presets/dependency-cruiser/.dependency-cruiser.json", c.built)},
			Own:   []wire.File{ownFile(".dependency-cruiser.json", c.own)}})
		if err != nil {
			t.Fatal(err)
		}
		var verdict string
		if len(resp.Lines) == 1 {
			verdict = string(resp.Lines[0].Verdict)
		}
		if verdict != c.verdict || len(resp.Missing) != c.missing || len(resp.Unread) != c.unread {
			t.Errorf("%s: %+v", c.own, resp)
		}
	}
}

// TestTypeOnlyImportsAreKept: the built file sets tsPreCompilationDeps to true, and a project whose config sets it to
// false, which wins over the built file's, is told so by the option's name.
func TestTypeOnlyImportsAreKept(t *testing.T) {
	req := buildOf(circular("r.1"))
	text := built(t, req).Files[0].Text
	doc, err := parseJSONC(text)
	if err != nil {
		t.Fatal(err)
	}
	options, err := json.Marshal(doc["options"])
	if err != nil || string(options) != `{"tsPreCompilationDeps":true}` {
		t.Errorf("the built options are %s (%v)", options, err)
	}
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Compare(wire.CompareRequest{ToolVersion: "18.9.0", Packages: req.Packages,
		Built: []wire.File{ownFile(builtPath, text)},
		Own:   []wire.File{ownFile(configName, `{"extends": "./`+builtPath+`", "options": {"tsPreCompilationDeps": false}}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Unread) != 1 || resp.Unread[0].File != configName || !strings.Contains(resp.Unread[0].Why, "options.tsPreCompilationDeps ") {
		t.Errorf("unread %+v, want options.tsPreCompilationDeps named", resp.Unread)
	}
}

// TestPlanOfAConfigThatExtendsTheBuiltFile: the built file is read before the run, and no other path is allowed.
func TestPlanOfAConfigThatExtendsTheBuiltFile(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Plan(planRequest(cfg(".dependency-cruiser.json", `{"extends": "./.gragas/presets/dependency-cruiser/.dependency-cruiser.json"}`)))
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Steps) == 0 || resp.Steps[0].Read == nil || resp.Steps[0].Read.Glob != builtPath {
		t.Errorf("steps %+v, want a read of the built file first", resp.Steps)
	}
}
