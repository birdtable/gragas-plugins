package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const ownFile = ".gragas/presets/spectral/" + ownName

const definition = `{"given":"$.info","then":{"field":"contact","function":"truthy"}}`

// two is the request's packages: a rule of spectral:oas as an error, and one the rulebook defines.
func two() []wire.BuildPackage {
	return []wire.BuildPackage{{Entries: []wire.BuildEntry{
		{PresetEntry: wire.PresetEntry{Key: "info-contact", Severity: wire.SeverityError, Rules: []string{"r.contact"}}},
		{PresetEntry: wire.PresetEntry{Key: "house-contact", Severity: wire.SeverityError, Value: wire.Value(definition), Rules: []string{"r.house"}}},
	}}}
}

func ownLinesOf(text string) wire.File {
	return wire.File{Path: ownFile, Data: wire.Bytes{Data: []byte(text)}}
}

// The project's value wins over the rulebook's key by key, and what it leaves unsaid stays the rulebook's.
func TestBuildTakesTheProjectsOwnLines(t *testing.T) {
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf(
		"description: ours\nrules:\n  info-contact: warn\n  house-contact: \"off\"\n  info-description: error\n")}})
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parse(res.Files[0].Text)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		on       bool
		severity int
	}{"info-contact": {true, 1}, "house-contact": {false, 0}, "info-description": {true, 0}} {
		if got := rules[name]; got.on != want.on || got.severity != want.severity {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	if !strings.Contains(res.Files[0].Text, `"description": "ours"`) || !strings.Contains(res.Files[0].Text, `"$.info"`) {
		t.Errorf("the built file: %s", res.Files[0].Text)
	}
}

func TestBuildTakesAMemberOfADefinition(t *testing.T) {
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf("rules:\n  house-contact:\n    given: $.x\n    then:\n      field: email\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Files[0].Text; !strings.Contains(text, `"$.x"`) || !strings.Contains(text, `"truthy"`) || !strings.Contains(text, `"email"`) {
		t.Errorf("the built file: %s", text)
	}
}

func TestBuildRefusesOwnLines(t *testing.T) {
	for name, c := range map[string]struct{ text, says string }{
		"a key of no config":   {"functions: [x]\n", `"functions"`},
		"another ruleset":      {"extends: ./other.yaml\n", "extends"},
		"a function not core":  {"rules:\n  house-contact:\n    then:\n      function: mine\n", "no core function"},
		"a rule of spectral's": {"rules:\n  info-contact:\n    given: $.x\n", "only its severity"},
		"no YAML mapping":      {"- a\n", ownName},
	} {
		_, err := (Spectral{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf(c.text)}})
		e, ok := err.(*wire.Error)
		if !ok || e.Path != "/own/0" || !strings.Contains(e.Message, c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := (Spectral{}).Build(wire.BuildRequest{Own: []wire.File{ownLinesOf("rules: {}\n"), ownLinesOf("rules: {}\n")}})
	if e, ok := err.(*wire.Error); !ok || e.Path != "/own/1" {
		t.Errorf("two own files: %v", err)
	}
}

// Only a rule's own value is read as its severity: below it, false or a severity's word over a mapping is what the
// project wrote.
func TestBuildKeepsAValueBelowARuleAsWritten(t *testing.T) {
	packages := two()
	packages[0].Entries[1].Value = wire.Value(`{"given":"$","then":{"function":"schema","functionOptions":{"schema":{"type":"object"}}}}`)
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: packages, Own: []wire.File{ownLinesOf("rules:\n  house-contact:\n    then:\n      functionOptions:\n        schema: false\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if text := res.Files[0].Text; strings.Contains(text, `"severity": "off"`) || !strings.Contains(text, `"schema": false`) {
		t.Errorf("the built file: %s", text)
	}
}

// A key left empty, its lines commented out, is no line: it takes nothing from the rulebook.
func TestBuildReadsAnEmptyKeyAsNoLine(t *testing.T) {
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf("rules:\n  # info-contact: off\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if rules, err := parse(res.Files[0].Text); err != nil || !rules["house-contact"].on || !rules["info-contact"].on {
		t.Errorf("the rulebook's rules are gone: %v %s", err, res.Files[0].Text)
	}
}

func TestBuildSwitchesADefinedRuleOff(t *testing.T) {
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf("rules:\n  house-contact: false\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if rules, err := parse(res.Files[0].Text); err != nil || rules["house-contact"].on {
		t.Errorf("house-contact is still on: %v %s", err, res.Files[0].Text)
	}
}

// compare names each line of the project's own that lowers a rule or changes what it matches.
func TestCompareNamesWhatAnOwnLineWeakens(t *testing.T) {
	for _, c := range []struct {
		text, rule string
		want       wire.Verdict
	}{
		{"info-contact: warn", "r.contact", wire.VerdictWeaker},
		{"info-contact: error", "r.contact", wire.VerdictCovered},
		{`house-contact: "off"`, "r.house", wire.VerdictWeaker},
		{"house-contact: {given: $.x}", "r.house", wire.VerdictWeaker},
		{"house-contact: {formats: [oas2]}", "r.house", wire.VerdictWeaker},
		{"house-contact: {message: hello}", "r.house", wire.VerdictCovered},
	} {
		out, err := (Spectral{}).Compare(wire.CompareRequest{Packages: two(), Own: []wire.File{ownLinesOf("rules:\n  " + c.text + "\n")}})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Unread) > 0 || len(out.Lines) != 1 || out.Lines[0].Verdict != c.want || out.Lines[0].Rule != c.rule || out.Lines[0].Line != 2 {
			t.Errorf("%s: %+v %+v, want %s", c.text, out.Lines, out.Unread, c.want)
		}
		for _, m := range out.Missing {
			if c.want == wire.VerdictWeaker && m.Rule == c.rule {
				t.Errorf("%s: named as weaker and as missing", c.text)
			}
		}
	}
}

func TestTheOwnFileIsTheManifests(t *testing.T) {
	data, err := os.ReadFile("4.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Build struct {
			Own string `json:"own"`
		} `json:"build"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Build.Own != ownName {
		t.Fatalf("build.own is %q", manifest.Build.Own)
	}
}
