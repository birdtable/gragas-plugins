package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key, options string, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Options: wire.Value(options), Rules: rules}}
}

func pack(folder string, entries ...wire.BuildEntry) wire.BuildPackage {
	return wire.BuildPackage{Folder: folder, Entries: entries}
}

func built(t *testing.T, req wire.BuildRequest) (string, []string) {
	t.Helper()
	got, err := GoVet{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, f := range got.Files {
		switch {
		case f.Path == placed && f.Role == wire.RoleBuilt:
			text = f.Text
		case f.Path != shownName || f.Role != wire.RoleShown:
			t.Errorf("file %s, %s", f.Path, f.Role)
		}
	}
	missed := []string{}
	for _, n := range got.NotDone {
		if n.Why == "" {
			t.Errorf("%+v says no why", n)
		}
		missed = append(missed, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
	}
	slices.Sort(missed)
	return text, missed
}

// TestBuildWritesTheBuildWhatIsOnAndTheFlags. Risk: a rule's analyzer or its list never reaches the run, which is
// green for a rule nobody held it to.
func TestBuildWritesTheBuildWhatIsOnAndTheFlags(t *testing.T) {
	text, missed := built(t, wire.BuildRequest{Packages: []wire.BuildPackage{
		pack("", entry("noassert", `{"build": "example.test/a/cmd/one"}`, "a.1"),
			entry("doubles", `{"build": "example.test/a/cmd/one", "flags": {"allow": ["a/x", "b/y"], "strict": ["true"], "max": ["3"], "one": ["w"]}}`, "a.2")),
		pack("svc", entry("noassert", `{"build": "example.test/a/cmd/one"}`, "a.1")),
	}})
	want := "{\n  \"build\": \"example.test/a/cmd/one\",\n  \"on\": [\n    \"doubles\",\n    \"noassert\"\n  ],\n  \"flags\": {\n    \"doubles.allow\": \"a/x,b/y\",\n    \"doubles.max\": \"3\",\n    \"doubles.one\": \"w\",\n    \"doubles.strict\": \"true\"\n  }\n}\n"
	if text != want || len(missed) != 0 {
		t.Errorf("wrote %q, missed %v; want %q", text, missed, want)
	}
	if _, err := parsePlaced(text); err != nil {
		t.Errorf("the plan refuses the built file: %v", err)
	}
}

// TestBuildNamesWhatGoVetCannotDo, never dropping it in silence.
func TestBuildNamesWhatGoVetCannotDo(t *testing.T) {
	trial := entry("trial", "", "a.1")
	trial.Trial = true
	lower := entry("lower", "", "a.2")
	lower.Severity = wire.SeverityWarning
	globs := entry("globs", "", "a.3")
	globs.Files, globs.Exempt = []string{"**/*_test.go"}, []string{"gen/**"}
	text, missed := built(t, wire.BuildRequest{
		Packages: []wire.BuildPackage{
			pack("", trial, lower, globs, entry("warned", "", "a.4"), entry("shown", `{"flags": {"f": ["1"]}}`, "a.5"),
				entry("gone", "", "a.6"), entry("shared", "", "a.7", "a.8"), entry("kept", "", "a.9")),
			pack("svc", entry("kept", "", "a.9")),
		},
		LeftOut: []wire.RuleLeftOut{{Rule: "a.6"}, {Rule: "a.7"}, {Rule: "a.9", Folders: []string{"svc"}}},
		Level:   []wire.RuleLevel{{Rule: "a.4", Level: wire.SetWarn}, {Rule: "a.5", Level: wire.SetReport}},
		Changed: []wire.RuleChange{{Rule: "a.1", Key: "trial", Folders: []string{"svc"}}},
	})
	want := "{\n  \"on\": [\n    \"globs\",\n    \"kept\",\n    \"lower\",\n    \"shared\",\n    \"trial\",\n    \"warned\"\n  ],\n  \"flags\": {}\n}\n"
	if text != want {
		t.Errorf("wrote %q, want %q", text, want)
	}
	// a.6 is left out, and its analyzer is off: nothing is left undone
	if got := []string{"a.1 change svc", "a.1 level-warn ", "a.2 level-warn ", "a.3 exempt ", "a.3 files ", "a.4 level-warn ", "a.5 level ", "a.7 leave-out ", "a.9 leave-out svc", "a.9 leave-out-folder svc"}; !slices.Equal(missed, got) {
		t.Errorf("missed %q, want %q", missed, got)
	}
}

// TestBuildNamesAFolderBelowThatAsksLess: one run vets the repository.
func TestBuildNamesAFolderBelowThatAsksLess(t *testing.T) {
	_, missed := built(t, wire.BuildRequest{
		Packages: []wire.BuildPackage{pack("", entry("one", "", "a.1"), entry("two", "", "a.2"), entry("three", "", "a.3"))},
		LeftOut:  []wire.RuleLeftOut{{Rule: "a.1", Folders: []string{"gen"}}},
		Level: []wire.RuleLevel{{Rule: "a.2", Level: wire.SetWarn, Folders: []string{"old"}},
			{Rule: "a.3", Level: wire.SetReport, Folders: []string{"new"}}},
	})
	if want := []string{"a.1 leave-out-folder gen", "a.2 level-warn old", "a.3 level new"}; !slices.Equal(missed, want) {
		t.Errorf("missed %q, want %q", missed, want)
	}
}

// TestBuildShowsWhatIsAtReport, and with nothing on places no file, whose on may not be empty, and still answers one:
// the contract takes no build with none.
func TestBuildShowsWhatIsAtReport(t *testing.T) {
	for name, req := range map[string]wire.BuildRequest{
		"nothing on": {LeftOut: []wire.RuleLeftOut{{Rule: "a.1"}}},
		"at report":  {Level: []wire.RuleLevel{{Rule: "a.1", Level: wire.SetReport}}},
		"no package": {Packages: []wire.BuildPackage{}},
	} {
		if req.Packages == nil {
			req.Packages = []wire.BuildPackage{pack("", entry("one", "", "a.1"))}
		}
		got, err := GoVet{}.Build(req)
		if err != nil || len(got.Files) != 1 || got.Files[0].Path != shownName || got.Files[0].Role != wire.RoleShown {
			t.Errorf("%s: %+v, %v", name, got.Files, err)
		}
	}
}

// TestBuildRefusesWhatItCannotHandOn, at the entry and naming it.
func TestBuildRefusesWhatItCannotHandOn(t *testing.T) {
	first := entry("doubles", `{"build": "example.test/a/cmd/one", "flags": {"allow": ["a"]}}`, "a.1")
	for name, c := range map[string]struct {
		e    wire.BuildEntry
		says string
	}{
		"another key":   {entry("doubles", `{"other": 1}`, "a.2"), "other"},
		"two values":    {entry("doubles", `{} {}`, "a.2"), "more than one value"},
		"a bad build":   {entry("doubles", `{"build": "a b"}`, "a.2"), "not an import path"},
		"a flag's name": {entry("doubles", `{"flags": {"a b": "c"}}`, "a.2"), "flag's name"},
		"a comma":       {entry("doubles", `{"flags": {"allow": ["a,b"]}}`, "a.2"), `"a,b" holds one`},
		"a word's kind": {entry("doubles", `{"flags": {"allow": [3]}}`, "a.2"), "3 is not text"},
		"an empty word": {entry("doubles", `{"flags": {"allow": ["a", ""]}}`, "a.2"), "no empty word"},
		"a text":        {entry("doubles", `{"flags": {"allow": "a,b"}}`, "a.2"), `write ["a","b"]`},
		"a number":      {entry("doubles", `{"flags": {"max": 3}}`, "a.2"), `write ["3"]`},
		"a boolean":     {entry("doubles", `{"flags": {"strict": true}}`, "a.2"), `write ["true"]`},
		"an object":     {entry("doubles", `{"flags": {"allow": {"a": "b"}}}`, "a.2"), "a value is"},
		"an empty flag": {entry("doubles", `{"flags": {"allow": null}}`, "a.2"), "a value is"},
		"an empty text": {entry("doubles", `{"flags": {"deny": ""}}`, "a.2"), "the flag deny: an empty value"},
		"an empty list": {entry("doubles", `{"flags": {"deny": []}}`, "a.2"), "the flag deny: an empty value"},
		"two builds":    {entry("doubles", `{"build": "example.test/other/x"}`, "a.2"), "one build runs"},
		"two words":     {entry("doubles", `{"flags": {"allow": ["other"]}}`, "a.2"), "another entry says"},
		"a go vet flag": {entry("toolexec", "", "a.2"), "is a flag of go vet"},
		"a dotted name": {entry("a.b", "", "a.2"), "no analyzer's name"},
		"a value":       {wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "clock", Target: "source", Value: wire.Value("3")}}, "value"},
		"a target":      {wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "clock", Target: "config"}}, "source"},
	} {
		_, err := GoVet{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", first, c.e)}})
		if err == nil || !strings.Contains(err.Error(), c.says) || !strings.Contains(err.Error(), c.e.Key) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

// TestBuildNamesTheBuildOfAnEntryThatIsOn: an entry that is off names none, in whichever order the entries come.
func TestBuildNamesTheBuildOfAnEntryThatIsOn(t *testing.T) {
	off := entry("aa", `{"build": "example.test/a/cmd/one"}`, "a.1")
	off.Off = true
	on := entry("bb", "", "a.2")
	for name, entries := range map[string][]wire.BuildEntry{"off first": {off, on}, "on first": {on, off}} {
		got, err := GoVet{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entries...)}})
		if err != nil || len(got.Files) != 1 || strings.Contains(got.Files[0].Text, "example.test/a/cmd/one") {
			t.Errorf("%s: %+v, %v", name, got.Files, err)
		}
	}
}

// TestBuildTakesNoLinesOfAProjectsOwn: gragas sends the file build.own names, and building without it would drop the
// project's lines and say nothing.
func TestBuildTakesNoLinesOfAProjectsOwn(t *testing.T) {
	_, err := GoVet{}.Build(wire.BuildRequest{Own: []wire.File{file("project.json", `{"on": ["extra"]}`)}})
	if err == nil || !strings.Contains(err.Error(), "delete project.json") {
		t.Errorf("%v", err)
	}
}

// TestWhatBuildTakesReadsBackAsAsked. Risk: check holds what entries reads in the placed file to the book's options, so
// a form that builds and reads back otherwise leaves its rule unjudged.
func TestWhatBuildTakesReadsBackAsAsked(t *testing.T) {
	const one = `"build": "example.test/a/cmd/one"`
	const flags = `"flags": {"allow": ["a", "b"]}`
	for name, c := range map[string]struct {
		root, svc string
		// refused is what the refusal says and the entry it names, both empty for a form that builds.
		refused, at string
	}{
		"no options":             {},
		"a build":                {root: "{" + one + "}"},
		"a list":                 {root: "{" + flags + "}"},
		"a build and a list":     {root: "{" + flags + ", " + one + "}"},
		"the same in two":        {root: "{" + one + ", " + flags + "}", svc: "{" + flags + ", " + one + "}"},
		"a list of one":          {root: `{"flags": {"allow": ["a"]}}`},
		"a text":                 {root: `{"flags": {"allow": "a,b"}}`, refused: `write ["a","b"]`, at: "/packages/0/entries/0"},
		"a number":               {root: `{"flags": {"max": 3}}`, refused: `write ["3"]`, at: "/packages/0/entries/0"},
		"a boolean":              {root: `{"flags": {"strict": false}}`, refused: `write ["false"]`, at: "/packages/0/entries/0"},
		"an empty list":          {root: `{"flags": {"allow": []}}`, refused: "an empty value", at: "/packages/0/entries/0"},
		"an empty object":        {root: `{}`, refused: "write no options", at: "/packages/0/entries/0"},
		"empty flags":            {root: `{"flags": {}}`, refused: "write no options", at: "/packages/0/entries/0"},
		"an empty build":         {root: `{"build": ""}`, refused: "write no options", at: "/packages/0/entries/0"},
		"a key in capitals":      {root: `{"Flags": {"allow": ["a"]}}`, refused: `{"flags":{"allow":["a"]}}`, at: "/packages/0/entries/0"},
		"a build in one only":    {root: "{" + one + "}", svc: "{}", refused: `{"build":"example.test/a/cmd/one"}`, at: "/packages/1/entries/0"},
		"no build in the first":  {svc: "{" + one + "}", refused: `{"build":"example.test/a/cmd/one"}`, at: "/packages/0/entries/0"},
		"flags in one only":      {root: "{" + flags + "}", refused: `{"flags":{"allow":["a","b"]}}`, at: "/packages/1/entries/0"},
		"other flags in another": {root: "{" + flags + "}", svc: `{"flags": {"deny": ["c"]}}`, refused: `{"flags":{"allow":["a","b"],"deny":["c"]}}`, at: "/packages/0/entries/0"},
	} {
		req := wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entry("vetlint", c.root, "a.1"))}}
		if c.svc != "" || strings.HasSuffix(name, "one only") {
			req.Packages = append(req.Packages, pack("svc", entry("vetlint", c.svc, "a.1")))
		}
		got, err := GoVet{}.Build(req)
		if c.refused != "" {
			var refusal *wire.Error
			if !errors.As(err, &refusal) || refusal.Code != wire.CodeRefused || refusal.Path != c.at || !strings.Contains(refusal.Message, c.refused) {
				t.Errorf("%s: %v, want %q at %s", name, err, c.refused, c.at)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		read, err := entriesOf(configs(got.Files[0].Text)...)
		if err != nil || len(read.Entries) != 1 {
			t.Errorf("%s: read back %+v, %v", name, read.Entries, err)
			continue
		}
		for _, p := range req.Packages {
			if same, err := sameOptions(p.Entries[0].Options, []byte(read.Entries[0].Options)); err != nil || !same {
				t.Errorf("%s: asked %s, read back %s, %v", name, p.Entries[0].Options, read.Entries[0].Options, err)
			}
		}
	}
}

// TestTheBooksFilledFlagsReadBack: the options of the rule book's go bindings that fill a flag from a project's place,
// as gragas fills one: a list, here each place's own example.
func TestTheBooksFilledFlagsReadBack(t *testing.T) {
	for rule, options := range map[string]string{
		"daemon.units.4":     `{"flags": {"writers": ["example.com/project/paths.Ledger@example.com/project/ledger"]}}`,
		"cli.environment.14": `{"flags": {"prompts": ["example.com/project/ui.Ask#2"]}}`,
		"arch.ports.14":      `{"flags": {"handle": ["example.com/project/db.Open"], "writers": ["example.com/project/executor"]}}`,
	} {
		got, err := GoVet{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entry("guard", options, rule))}})
		if err != nil {
			t.Errorf("%s: %v", rule, err)
			continue
		}
		read, err := entriesOf(configs(got.Files[0].Text)...)
		if err != nil || len(read.Entries) != 1 {
			t.Errorf("%s: read back %+v, %v", rule, read.Entries, err)
			continue
		}
		if same, err := sameOptions(wire.Value(options), []byte(read.Entries[0].Options)); err != nil || !same {
			t.Errorf("%s: read back %s, %v", rule, read.Entries[0].Options, err)
		}
	}
}
