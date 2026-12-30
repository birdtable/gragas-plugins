package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const ownFile = ".gragas/presets/oasdiff/" + ownName

// two is the request's packages: two rules asked as errors.
func two() []wire.BuildPackage {
	entries := []wire.BuildEntry{}
	for _, key := range errorRules[:2] {
		entries = append(entries, wire.BuildEntry{Target: target, Key: key, Severity: wire.SeverityError, Rules: []string{"r." + key}})
	}
	return []wire.BuildPackage{{Entries: entries}}
}

func ownLines(text string) wire.File {
	return wire.File{Path: ownFile, Data: wire.Bytes{Data: []byte(text)}}
}

// The project's level wins over the rulebook's, rule by rule, and a rule it does not name stays the rulebook's.
func TestBuildTakesTheProjectsOwnLines(t *testing.T) {
	res, err := (Oasdiff{}).Build(wire.BuildRequest{Packages: two(),
		Own: []wire.File{ownLines(errorRules[0] + " warn\n" + errorRules[2] + " ERR\n" + infoRules[0] + " info\n")}})
	if err != nil {
		t.Fatal(err)
	}
	lines := "\n" + res.Files[0].Text
	for _, want := range []string{errorRules[0] + " warn", errorRules[1] + " err", errorRules[2] + " err", infoRules[0] + " info", errorRules[3] + " none"} {
		if strings.Count(lines, "\n"+want+"\n") != 1 {
			t.Errorf("the built file does not hold the one line %q", want)
		}
	}
}

func TestBuildRefusesOwnLines(t *testing.T) {
	for name, c := range map[string]struct{ text, says string }{
		"no rule of oasdiff": {"brand-new err\n", "no rule of oasdiff"},
		"no level":           {errorRules[0] + " off\n", "no level"},
		"a comment":          {"# why it is off\n", "not a rule and a level"},
	} {
		_, err := (Oasdiff{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLines(c.text)}})
		e, ok := err.(*wire.Error)
		if !ok || e.Path != "/own/0" || !strings.Contains(e.Message, c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := (Oasdiff{}).Build(wire.BuildRequest{Own: []wire.File{ownLines(""), ownLines("")}})
	if e, ok := err.(*wire.Error); !ok || e.Path != "/own/1" {
		t.Errorf("two own files: %v", err)
	}
}

// compare names the line of the project's own file that reports less than the rulebook asks.
func TestCompareNamesWhatAnOwnLineWeakens(t *testing.T) {
	out, err := (Oasdiff{}).Compare(wire.CompareRequest{Packages: two(),
		Own: []wire.File{ownLines(errorRules[1] + " err\n" + errorRules[0] + " warn\n")}})
	if err != nil {
		t.Fatal(err)
	}
	weaker := []wire.CompareLine{}
	for _, l := range out.Lines {
		if l.Verdict == wire.VerdictWeaker {
			weaker = append(weaker, l)
		}
	}
	if len(weaker) != 1 || weaker[0].Line != 2 || weaker[0].Rule != "r."+errorRules[0] || weaker[0].File != ownFile {
		t.Fatalf("weaker lines: %+v", weaker)
	}
}

func TestTheOwnFileIsTheManifests(t *testing.T) {
	data, err := os.ReadFile("5.0.0/plugin.json")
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
