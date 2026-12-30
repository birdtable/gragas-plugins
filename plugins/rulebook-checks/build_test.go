package main

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func built(t *testing.T, req wire.BuildRequest) (map[string]string, []string) {
	t.Helper()
	res, err := Checks{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, f := range res.Files {
		files[f.Path] = f.Text
	}
	var missed []string
	for _, n := range res.NotDone {
		missed = append(missed, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
	}
	return files, missed
}

// readBack is the entries of a built checks.json, as key to entry.
func readBack(t *testing.T, text string) map[string]wire.Entry {
	t.Helper()
	res, err := Checks{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(placed, text)}), Target: "config"})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]wire.Entry{}
	for _, e := range res.Entries {
		out[e.Key] = e
	}
	return out
}

// globs are the files and exempt of one check in a built checks.json.
func globs(t *testing.T, text, key string) (files, exempt []string) {
	t.Helper()
	var c struct {
		Checks map[string]struct{ Files, Exempt []string }
	}
	if err := jsonUnmarshal(text, &c); err != nil {
		t.Fatal(err)
	}
	return c.Checks[key].Files, c.Checks[key].Exempt
}

// TestBuiltReadsBack: what Build writes, Entries reads as the same level and options.
func TestBuiltReadsBack(t *testing.T) {
	e := entry("a/b", wire.SeverityError, "r.1", "r.2")
	e.Options = wire.Value(`{"z":[1,2],"a":{"y":1,"x":2}}`)
	trial := entry("c/d", wire.SeverityError, "r.3")
	trial.Trial = true
	files, missed := built(t, build(pkg("", e, trial)))
	got := readBack(t, files[configName])
	want := map[string]wire.Entry{
		"a/b": {Key: "a/b", On: true, Severity: wire.SeverityError, Options: wire.Value(`{"a":{"x":2,"y":1},"z":[1,2]}`)},
		"c/d": {Key: "c/d", On: true, Severity: wire.SeverityWarning},
	}
	if !reflect.DeepEqual(got, want) || len(missed) != 0 || len(files) != 1 {
		t.Errorf("read back %+v, not done %v, %d files", got, missed, len(files))
	}
}

// TestFolders: one file holds every folder's entry, and it never checks less than a package asks.
func TestFolders(t *testing.T) {
	with := func(files, exempt []string) wire.BuildEntry {
		e := entry("a/b", wire.SeverityError, "r.1")
		e.Files, e.Exempt = append([]string{}, files...), append([]string{}, exempt...)
		return e
	}
	off := with(nil, nil)
	off.Off = true
	for _, c := range []struct {
		name          string
		req           wire.BuildRequest
		files, exempt []string
		missed        []string
	}{
		{"a folder alone", build(pkg("web", with(nil, []string{"**/gen/**"}))), []string{"web/**"}, []string{"web/**/gen/**"}, nil},
		{"two folders", build(pkg("api", with([]string{"**/*.go"}, nil)), pkg("web", with(nil, nil))), []string{"api/**/*.go", "web/**"}, []string{}, nil},
		{"a folder has it off", build(pkg("", with(nil, nil)), pkg("web", off)), []string{}, []string{"web/**"}, nil},
		{"off above one that has it on", build(pkg("", with(nil, nil)), pkg("web", off), pkg("web/app", with(nil, nil))), []string{}, []string{}, []string{"r.1 exempt "}},
		{"an exempt that would hide another folder's files", build(pkg("", with(nil, []string{"**/gen/**"})), pkg("web", with(nil, nil))), []string{}, []string{}, []string{"r.1 exempt "}},
		{"an exempt beside another folder", build(pkg("", with(nil, []string{"docs/**"})), pkg("web", with(nil, nil))), []string{}, []string{"docs/**"}, nil},
		{"a glob the folder cannot hold", build(pkg("web", with([]string{"*.md"}, nil))), []string{"web/**"}, []string{}, []string{"r.1 files web"}},
		{"repository", build(pkg("", with([]string{"repository"}, nil))), []string{}, []string{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			text, missed := built(t, c.req)
			files, exempt := globs(t, text[configName], "a/b")
			if !slices.Equal(files, c.files) || !slices.Equal(exempt, c.exempt) || !slices.Equal(missed, c.missed) {
				t.Errorf("files %q exempt %q not done %q, want %q %q %q", files, exempt, missed, c.files, c.exempt, c.missed)
			}
		})
	}
}

// TestDecisions: a decision changes a check only where it holds for all the check's rules.
func TestDecisions(t *testing.T) {
	out := func(rule string, folders ...string) wire.RuleLeftOut {
		return wire.RuleLeftOut{Rule: rule, Folders: append([]string{}, folders...), Until: "3000-01-01"}
	}
	lower := func(rule string, level wire.RuleSetting, folders ...string) wire.RuleLevel {
		return wire.RuleLevel{Rule: rule, Level: level, Folders: append([]string{}, folders...)}
	}
	two := entry("a/b", wire.SeverityError, "r.1", "r.2")
	for _, c := range []struct {
		name   string
		out    []wire.RuleLeftOut
		level  []wire.RuleLevel
		want   wire.Severity // "" is no checks.json
		exempt []string
		missed []string
	}{
		{"both left out", []wire.RuleLeftOut{out("r.1"), out("r.2")}, nil, "", nil, nil},
		{"one left out", []wire.RuleLeftOut{out("r.1")}, nil, wire.SeverityError, []string{}, []string{"r.1 leave-out "}},
		{"both left out of a folder", []wire.RuleLeftOut{out("r.1", "web"), out("r.2", "web")}, nil, wire.SeverityError, []string{"web/**"}, nil},
		{"one left out of a folder", []wire.RuleLeftOut{out("r.2", "web")}, nil, wire.SeverityError, []string{}, []string{"r.2 leave-out web"}},
		{"both report", nil, []wire.RuleLevel{lower("r.1", wire.SetReport), lower("r.2", wire.SetReport)}, wire.SeverityInfo, []string{}, nil},
		{"report and warn", nil, []wire.RuleLevel{lower("r.1", wire.SetReport), lower("r.2", wire.SetWarn)}, wire.SeverityWarning, []string{}, nil},
		{"one lowered", nil, []wire.RuleLevel{lower("r.1", wire.SetWarn)}, wire.SeverityError, []string{}, []string{"r.1 level "}},
		{"lowered in a folder", nil, []wire.RuleLevel{lower("r.1", wire.SetWarn, "web")}, wire.SeverityError, []string{}, []string{"r.1 level web"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := build(pkg("", two))
			req.LeftOut, req.Level = append(req.LeftOut, c.out...), append(req.Level, c.level...)
			files, missed := built(t, req)
			var got wire.Severity
			var exempt []string
			if text, ok := files[configName]; ok {
				got = readBack(t, text)["a/b"].Severity
				_, exempt = globs(t, text, "a/b")
			} else if files[shownName] == "" {
				t.Error("a build with no check answers no file")
			}
			if got != c.want || !slices.Equal(exempt, c.exempt) || !slices.Equal(missed, c.missed) {
				t.Errorf("level %q exempt %q not done %q, want %q %q %q", got, exempt, missed, c.want, c.exempt, c.missed)
			}
		})
	}
}

// TestBuildRefuses: what the file cannot hold is refused at its place, not dropped.
func TestBuildRefuses(t *testing.T) {
	ok := entry("a/b", wire.SeverityError, "r.1")
	with := func(f func(*wire.BuildEntry)) wire.BuildEntry {
		e := ok
		f(&e)
		return e
	}
	options := func(s string) wire.BuildEntry {
		return with(func(e *wire.BuildEntry) { e.Options = wire.Value(s) })
	}
	cases := map[string]struct {
		req  wire.BuildRequest
		path string
	}{
		"a key":           {build(pkg("", with(func(e *wire.BuildEntry) { e.Key = "a" }))), "/packages/0/entries/0/key"},
		"a value":         {build(pkg("", with(func(e *wire.BuildEntry) { e.Value = wire.Value(`1`) }))), "/packages/0/entries/0/value"},
		"no rule":         {build(pkg("", with(func(e *wire.BuildEntry) { e.Rules = nil }))), "/packages/0/entries/0/rules"},
		"a severity":      {build(pkg("", with(func(e *wire.BuildEntry) { e.Severity = "" }))), "/packages/0/entries/0/severity"},
		"not an object":   {build(pkg("", options(`[1]`))), "/packages/0/entries/0/options"},
		"a member's name": {build(pkg("", options(`{"files":[]}`))), "/packages/0/entries/0/options"},
		"not yet run":     {build(pkg("", options(`{"places":{}}`))), "/packages/0/entries/0/options"},
		"two option sets": {build(pkg("", options(`{"n":1}`)), pkg("web", options(`{"n":2}`))), "/packages/1/entries/0/options"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Checks{}.Build(c.req)
			var refused *wire.Error
			if !errors.As(err, &refused) || refused.Code != wire.CodeRefused || refused.Path != c.path {
				t.Errorf("answered %v, want refused at %s", err, c.path)
			}
		})
	}
}

// TestEntriesUnreadable: a config the runner would not take is not read as entries.
func TestEntriesUnreadable(t *testing.T) {
	const good = `"rules":["r.1"],"level":"error","files":[],"exempt":[]`
	for name, text := range map[string]string{
		"not json":       `{`,
		"another member": `{"checks":{"a/b":{` + good + `}},"more":1}`,
		"no check":       `{"checks":{}}`,
		"a key":          `{"checks":{"a":{` + good + `}}}`,
		"a key twice":    `{"checks":{"a/b":{` + good + `},"a/b":{` + good + `}}}`,
		"no exempt":      `{"checks":{"a/b":{"rules":["r.1"],"level":"error","files":[]}}}`,
		"files null":     `{"checks":{"a/b":{"rules":["r.1"],"level":"error","files":null,"exempt":[]}}}`,
		"no rule":        `{"checks":{"a/b":{"rules":[],"level":"error","files":[],"exempt":[]}}}`,
		"another level":  `{"checks":{"a/b":{"rules":["r.1"],"level":"off","files":[],"exempt":[]}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Checks{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(placed, text)}), Target: "config"})
			var bad *wire.Error
			if !errors.As(err, &bad) || bad.Code != wire.CodeUnreadable || bad.Path != "/config/0/data" {
				t.Errorf("answered %v, want unreadable at /config/0/data", err)
			}
		})
	}
}

func jsonUnmarshal(text string, v any) error { return json.Unmarshal([]byte(text), v) }
