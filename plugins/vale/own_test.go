package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const ownFile = ".gragas/presets/vale/" + ownName

// two is the request's packages: two rules of a style, asked as errors.
func two() []wire.BuildPackage {
	entries := []wire.BuildEntry{}
	for _, key := range []string{"House.One", "House.Two"} {
		entries = append(entries, wire.BuildEntry{Target: "prose", Key: key, Severity: wire.SeverityError, Rules: []string{"r." + key}})
	}
	return []wire.BuildPackage{{Entries: entries}}
}

func ownLinesOf(text string) wire.File {
	return wire.File{Path: ownFile, Data: wire.Bytes{Data: []byte(text)}}
}

// The project's value wins over the rulebook's key by key, and what it leaves unsaid stays the rulebook's.
func TestBuildTakesTheProjectsOwnLines(t *testing.T) {
	for text, want := range map[string]string{
		"[*.md]\nHouse.One = NO\nVale.Spelling = YES\n":                                                   "StylesPath = styles\n\n[*.md]\nHouse.One = NO\nHouse.Two = error\nVale.Spelling = YES\n",
		"StylesPath = docs/styles\nVocab = ours\nMinAlertLevel = warning\n[*.md]\nBasedOnStyles = Vale\n": "StylesPath = docs/styles\nVocab = ours\nMinAlertLevel = warning\n\n[*.md]\nBasedOnStyles = Vale\nHouse.One = error\nHouse.Two = error\n",
	} {
		res, err := (Vale{}).Build(wire.BuildRequest{Mark: "m", Packages: two(), Own: []wire.File{ownLinesOf(text)}})
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Files[0].Text; got != "# m\n"+want {
			t.Errorf("built %q, want %q", got, "# m\n"+want)
		}
	}
	res, err := (Vale{}).Build(wire.BuildRequest{Mark: "m", Own: []wire.File{ownLinesOf("Vocab = ours\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "# m\nStylesPath = styles\nVocab = ours\n\n[*.md]\n"; res.Files[0].Text != want {
		t.Errorf("a vocabulary and no rule: %q", res.Files[0].Text)
	}
}

func TestBuildRefusesOwnLines(t *testing.T) {
	for name, c := range map[string]struct{ text, says string }{
		"a key that drops text": {"[*.md]\nTokenIgnores = x\n", "takes text out"},
		"another section":       {"[*]\nHouse.One = NO\n", "one section"},
		"a path outside":        {"StylesPath = ../styles\n", "inside the project"},
	} {
		_, err := (Vale{}).Build(wire.BuildRequest{Packages: two(), Own: []wire.File{ownLinesOf(c.text)}})
		e, ok := err.(*wire.Error)
		if !ok || e.Path != "/own/0" || !strings.Contains(e.Message, c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := (Vale{}).Build(wire.BuildRequest{Own: []wire.File{ownLinesOf(""), ownLinesOf("")}})
	if e, ok := err.(*wire.Error); !ok || e.Path != "/own/1" {
		t.Errorf("two own files: %v", err)
	}
}

// more is two() with a rule of Vale's own and one a package switches off.
func more() []wire.BuildPackage {
	p := two()
	p[0].Entries = append(p[0].Entries,
		wire.BuildEntry{Target: "prose", Key: "Vale.Spelling", Severity: wire.SeverityError, Rules: []string{"r.spelling"}},
		wire.BuildEntry{Target: "prose", Key: "House.Off", Off: true, Rules: []string{"r.off"}})
	return p
}

// compare names each line of the project's own that reports less: a rule's, a vocabulary's and a styles folder's.
func TestCompareNamesWhatAnOwnLineWeakens(t *testing.T) {
	for text, want := range map[string][]string{
		"[*.md]\nHouse.One = NO\nHouse.Two = error\n": {"2 r.House.One"},
		"Vocab = ours\n":                               {"1 r.House.One", "1 r.House.Two", "1 r.spelling"},
		"StylesPath = docs/styles\n":                   {"1 r.House.One", "1 r.House.Two"},
		"StylesPath = styles\nMinAlertLevel = error\n": {},
	} {
		out, err := (Vale{}).Compare(wire.CompareRequest{Packages: more(), Own: []wire.File{ownLinesOf(text)}})
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, l := range out.Lines {
			if l.Verdict == wire.VerdictWeaker {
				got = append(got, fmt.Sprintf("%d %s", l.Line, l.Rule))
			}
		}
		if len(out.Unread) > 0 || !slices.Equal(got, want) {
			t.Errorf("%q: weaker %v, want %v, unread %v", text, got, want, out.Unread)
		}
	}
}

// Vale does not run a rule under the config's lowest level, and the project's own run of it passes none.
func TestCompareNamesALevelThatSilencesAWarning(t *testing.T) {
	packages := two()
	packages[0].Entries[1].Severity = wire.SeverityWarning
	for level, want := range map[string]int{"error": 1, "warning": 0, "suggestion": 0} {
		out, err := (Vale{}).Compare(wire.CompareRequest{Packages: packages, Own: []wire.File{ownLinesOf("MinAlertLevel = " + level + "\n")}})
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		for _, l := range out.Lines {
			if l.Verdict == wire.VerdictWeaker && l.Rule == packages[0].Entries[1].Rules[0] && l.Line == 1 {
				got++
			}
		}
		if got != want {
			t.Errorf("MinAlertLevel = %s: %+v, want %d weaker", level, out.Lines, want)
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
