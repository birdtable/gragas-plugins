package main

import (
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
		`{"flag": {}}`:                                     "does not read",
		`{"flags": {}}`:                                    "an entry's options name it",
	} {
		_, err := GoVet{}.Plan(plan(1, read(file("tools/go.mod", two), file(placedAt, text))))
		if err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", text, err, says)
		}
	}
}
