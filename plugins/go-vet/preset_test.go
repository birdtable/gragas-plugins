package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key, options string) wire.PresetEntry {
	return wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Options: wire.Value(options), Rules: []string{"a.b.1"}}
}

// TestPresetWritesTheBuildAndTheFlags: the file holds the one build the entries name and each flag as go vet takes it.
// Risk: a rule's list never reaches its analyzer, and the run is green for a rule nobody held it to.
func TestPresetWritesTheBuildAndTheFlags(t *testing.T) {
	for name, c := range map[string]struct {
		entries []wire.PresetEntry
		want    string
	}{
		"no options": {[]wire.PresetEntry{entry("vetlint", "")}, "{\n  \"flags\": {}\n}\n"},
		"a build, a list and words": {[]wire.PresetEntry{
			entry("doubles", `{"build": "example.test/a/cmd/one", "flags": {"allow": ["a/x", "b/y"], "strict": true, "max": 3}}`),
			entry("clock", `{"build": "example.test/a/cmd/one", "flags": {"pkg": "time"}}`),
		}, "{\n  \"build\": \"example.test/a/cmd/one\",\n  \"flags\": {\n    \"clock.pkg\": \"time\",\n    \"doubles.allow\": \"a/x,b/y\",\n    \"doubles.max\": \"3\",\n    \"doubles.strict\": \"true\"\n  }\n}\n"},
	} {
		got, err := GoVet{}.Preset(wire.PresetRequest{Entries: c.entries})
		if err != nil || len(got.Files) != 1 || got.Files[0].Path != placed || got.Files[0].Text != c.want {
			t.Errorf("%s: %+v, %v; want %q", name, got.Files, err, c.want)
		}
	}
}

// TestPresetRefusesWhatItCannotHandOn, naming what it cannot.
func TestPresetRefusesWhatItCannotHandOn(t *testing.T) {
	for options, says := range map[string]string{
		`{"other": 1}`:                       "other",
		`{"build": "a b"}`:                   "not an import path",
		`{"flags": {"a b": "c"}}`:            "flag's name",
		`{"flags": {"allow": ["a,b"]}}`:      "no comma",
		`{"flags": {"allow": {"a": "b"}}}`:   "a value is",
		`{"build": "example.test/other/x"}`:  "one build runs",
		`{"flags": {"allow": "other/word"}}`: "another entry says",
	} {
		first := entry("doubles", `{"build": "example.test/a/cmd/one", "flags": {"allow": "a"}}`)
		_, err := GoVet{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{first, entry("doubles", options)}})
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", options, err, says)
		}
	}
}

// TestPlanTakesTheBuildAndTheFlagsFromThePlacedFile: of several tool lines the named one is asked for, and go vet gets
// the flags in one order. Risk: a project with several tools cannot run the analyzers, or runs them without the rules.
func TestPlanTakesTheBuildAndTheFlagsFromThePlacedFile(t *testing.T) {
	two := "module x\ntool (\n\texample.test/a/cmd/one\n\texample.test/b/cmd/one\n)\n"
	have := read(file("tools/go.mod", two), file(placedAt, `{"build": "example.test/b/cmd/one", "flags": {"z.b": "2", "a.c": "x,y"}}`))
	first, err := GoVet{}.Plan(plan(1, have))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(first.Steps[1].Run.Argv, " "); got != "tool -modfile=tools/go.mod -n example.test/b/cmd/one" {
		t.Errorf("asked %q", got)
	}
	then, err := GoVet{}.Plan(plan(2, have, ran(0, "/cache/one\n", "")))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(then.Steps[0].Run.Argv, " "); got != "vet -json -vettool=/cache/one -a.c=x,y -z.b=2 ./..." {
		t.Errorf("ran %q", got)
	}
	for text, says := range map[string]string{
		`{"build": "example.test/c/cmd/one", "flags": {}}`: "has no tool line",
		`{"flags": {"nodot": "1"}}`:                        "no <analyzer>.<flag>",
		``:                                                 "does not read",
		`{"flags": {"a.b": "1"`:                            "does not read",
		`{"flag": {}}`:                                     "does not read",
		`{}`:                                               "no flags key",
		`{"Flags": {}}`:                                    "no key",
		`{"flags": {}, "flags": {}}`:                       "given twice",
		`{"flags": {"a.b": "1", "a.b": "2"}}`:              "given twice",
		`{"flags": {}} }`:                                  "more than one value",
		`{"flags": {"a.b": null}}`:                         "a string is wanted",
		`{"build": "-x", "flags": {}}`:                     "not an import path",
		`{"flags": {}}`:                                    "an entry's options name it",
	} {
		_, err := GoVet{}.Plan(plan(1, read(file("tools/go.mod", two), file(placedAt, text))))
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", text, err, says)
		}
	}
}

// TestPlanWithNoPlacedFileIsNoRun, in either round that reads it. Risk: a project whose file is gone is vetted with no
// flag, and comes out clean for rules nothing held it to.
func TestPlanWithNoPlacedFileIsNoRun(t *testing.T) {
	have := read(file("tools/go.mod", "module x\ntool example.test/a/cmd/one\n"))
	for _, req := range []wire.PlanRequest{plan(1, have), plan(2, have, ran(0, "/cache/one\n", ""))} {
		if _, err := (GoVet{}).Plan(req); err == nil || !strings.Contains(err.Error(), placedAt+" is not there") {
			t.Errorf("round %d: %v", req.Round, err)
		}
	}
}

// TestPlanRefusesABuildThatIsAFlag: a quoted tool line may hold anything.
func TestPlanRefusesABuildThatIsAFlag(t *testing.T) {
	mod := "module x\ntool \"-modfile=other\"\n"
	_, err := GoVet{}.Plan(plan(1, read(file("tools/go.mod", mod), file(placedAt, `{"build": "-modfile=other", "flags": {}}`))))
	if err == nil || !strings.Contains(err.Error(), "not an import path") {
		t.Errorf("%v", err)
	}
}

// TestPlacedAtIsWhereTheEnginePlaces: the engine's folder is the manifest's tool, and its file the one placed.
func TestPlacedAtIsWhereTheEnginePlaces(t *testing.T) {
	raw, err := os.ReadFile("4.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Tool  string
		Place []string
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Place) != 1 || placedAt != ".gragas/presets/"+m.Tool+"/"+m.Place[0] {
		t.Errorf("placedAt %q; the engine places %v of tool %q", placedAt, m.Place, m.Tool)
	}
}

// TestPresetRefusesAValue: a value nothing takes is not dropped without a word.
func TestPresetRefusesAValue(t *testing.T) {
	e := entry("clock", "")
	e.Value = wire.Value("3")
	if _, err := (GoVet{}).Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}}); err == nil || !strings.Contains(err.Error(), "clock") {
		t.Errorf("%v", err)
	}
}
