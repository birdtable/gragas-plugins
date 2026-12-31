package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func packages(values map[string]string) []wire.BuildPackage {
	rule := map[string]string{archivesKey: "supply.licences.6", changelogKey: "supply.release.5"}
	entries := []wire.BuildEntry{}
	for _, k := range []string{archivesKey, changelogKey} {
		v, ok := values[k]
		if !ok {
			continue
		}
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: k, Target: "source", Severity: wire.SeverityError, Rules: []string{rule[k]}}, Files: []string{}, Exempt: []string{}}
		if v != "" {
			e.Value = wire.Value(v)
		}
		entries = append(entries, e)
	}
	return []wire.BuildPackage{{Tags: []string{}, Entries: entries}}
}

var both = map[string]string{archivesKey: `["LICENSE","NOTICE"]`, changelogKey: "false"}

func own(text string) []wire.File {
	return []wire.File{{Path: ".goreleaser.yaml", Data: wire.Bytes{Data: []byte(text)}}}
}

// TestCompare: each row's lines are "<line> <rule>".
func TestCompare(t *testing.T) {
	const archives = "archives:\n  - files: [LICENSE, NOTICE]\n"
	for name, c := range map[string]struct{ text, want string }{
		"both named":            {archives, ""},
		"patterns":              {"archives:\n  - files: ['LICENSE*', {src: 'NOTICE*'}]\n", ""},
		"the changelog kept":    {archives + "changelog:\n  disable: false\n", ""},
		"the changelog off":     {archives + "changelog:\n  disable: true\n", "4 supply.release.5"},
		"no archives":           {"builds: []\n", "1 supply.licences.6"},
		"no files":              {"archives:\n  - formats: [zip]\n", "2 supply.licences.6"},
		"one archive lacks one": {"archives:\n  - files: [LICENSE, NOTICE]\n  - files: [LICENSE]\n", "3 supply.licences.6"},
		"a bare binary":         {"archives:\n  - formats: [binary]\n    files: [LICENSE, NOTICE]\n", "2 supply.licences.6"},
		"a binary for one os":   {"archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        formats: [binary]\n", "4 supply.licences.6"},
		"binary, the old key":   {"archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        format: binary\n", "4 supply.licences.6"},
		"a zip for one os":      {"archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        formats: zip\n", ""},
		"both keys":             {"archives:\n  - files: [LICENSE, NOTICE]\n    format: binary\n    formats: [zip]\n", "2 supply.licences.6"},
		"both keys, one os":     {"archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        format: binary\n        formats: [zip]\n", "4 supply.licences.6"},
		"a meta archive":        {"archives:\n  - meta: true\n  - files: [LICENSE, NOTICE]\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(both), Own: own(c.text)})
			if err != nil || len(got.Unread) != 0 {
				t.Fatal(err, got.Unread)
			}
			lines := []string{}
			for _, l := range got.Lines {
				lines = append(lines, fmt.Sprintf("%d %s", l.Line, l.Rule))
			}
			if s := strings.Join(lines, "; "); s != c.want {
				t.Errorf("got %q, want %q", s, c.want)
			}
		})
	}
}

// TestCompareSaysWhatItCannotSee: a template, and a pattern path.Match does not read, are unseen and never weaker or
// held without a word.
func TestCompareSaysWhatItCannotSee(t *testing.T) {
	const archives = "archives:\n  - files: [LICENSE, NOTICE]\n"
	for name, c := range map[string]struct {
		text   string
		unseen int
		lines  int
	}{
		"included files":           {"includes:\n  - from_url:\n      url: example.com/a.yaml\narchives:\n  - files: [LICENSE]\n", 1, 0},
		"no included file":         {archives + "includes: []\n", 0, 0},
		"included by a merge key":  {"<<: {includes: [{from_file: {path: a.yaml}}]}\n", 1, 0},
		"a template":               {archives + "changelog:\n  disable: '{{ .Env.X }}'\n", 1, 0},
		"a string that says true":  {archives + "changelog:\n  disable: 'true'\n", 0, 1},
		"a string that says false": {archives + "changelog:\n  disable: 'false'\n", 0, 0},
		"any file at any depth":    {"archives:\n  - files: ['**/*']\n", 1, 0},
		"a choice of names":        {"archives:\n  - files: ['{LICENSE,NOTICE}']\n", 1, 0},
		"one could be held":        {"archives:\n  - files: ['./NOTICE{,.md}']\n", 1, 1},
		"a folder holds none":      {"archives:\n  - files: [README.md, 'docs/**']\n", 0, 1},
		"held beside a pattern":    {"archives:\n  - files: [LICENSE, NOTICE, 'docs/**']\n", 0, 0},
		"a binary holds none":      {"archives:\n  - formats: [binary]\n    files: ['**/*']\n", 0, 1},
		"a file left out":          {"archives:\n  - files: [LICENSE]\n", 0, 1},
	} {
		got, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(both), Own: own(c.text)})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Unseen) != c.unseen || len(got.Lines) != c.lines || len(got.Unread) != 0 {
			t.Errorf("%s: lines %+v, unseen %+v", name, got.Lines, got.Unseen)
		}
	}
}

func TestAFileThatDoesNotReadIsUnread(t *testing.T) {
	got, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(both), Own: own("archives: {")})
	if err != nil || len(got.Unread) != 1 || len(got.Lines) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestAWrongTypeSaysWhatIsWrong(t *testing.T) {
	got, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(both), Own: own("archives: foo\n")})
	if err != nil || len(got.Unread) != 1 || !strings.Contains(got.Unread[0].Why, "cannot unmarshal !!str `foo`") {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestNoConfigIsMissing(t *testing.T) {
	got, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(both), Own: []wire.File{}})
	if err != nil {
		t.Fatal(err)
	}
	rules := []string{}
	for _, m := range got.Missing {
		rules = append(rules, m.Rule)
	}
	if s, want := strings.Join(rules, " "), "supply.licences.6 supply.release.5"; s != want {
		t.Errorf("missing %q, want %q", s, want)
	}
}

func TestAnEntryWithNoValueIsNotDone(t *testing.T) {
	got, err := Goreleaser{}.Build(wire.BuildRequest{Packages: packages(map[string]string{archivesKey: ""})})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].What != "value" || got.Files[0].Text != header+"{}\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAValueOfAnotherKindIsRefused(t *testing.T) {
	for key, value := range map[string]string{archivesKey: `["LICENSE*"]`, changelogKey: `"no"`} {
		if _, err := (Goreleaser{}).Build(wire.BuildRequest{Packages: packages(map[string]string{key: value})}); err == nil {
			t.Errorf("%s took %s", key, value)
		}
	}
}
