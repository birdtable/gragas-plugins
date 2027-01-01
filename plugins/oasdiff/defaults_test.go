package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// releaseLevels is each rule's default level as the release's stored list has it, which TestTheStoredRulesAreTheToolsOwn
// holds to the pinned oasdiff's own output. The tests here read it, not rules.go, so a default that moves is seen.
func releaseLevels(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "rules.txt"))
	if err != nil {
		t.Fatal(err)
	}
	words := map[string]string{"error": "err", "warning": "warn", "info": "info"}
	out := map[string]string{}
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) == 2 && words[f[1]] != "" {
			out[f[0]] = words[f[1]]
		}
	}
	return out
}

const (
	named  = "api-removed-without-deprecation"
	off    = "api-path-removed-without-deprecation"
	raised = "api-operation-id-removed"
)

func bound(key string, severity wire.Severity, rule string) wire.BuildEntry {
	e := wire.BuildEntry{Files: []string{}, Exempt: []string{}}
	e.Key, e.Target, e.Severity, e.Rules = key, target, severity, []string{rule}
	return e
}

func switchedOff(key, rule string) wire.BuildEntry {
	e := bound(key, "", rule)
	e.Off = true
	return e
}

// defaultsAsked binds the entry at severity, beside one check at warning and one switched off.
func defaultsAsked(severity wire.Severity) []wire.BuildPackage {
	return []wire.BuildPackage{{Entries: []wire.BuildEntry{
		bound("default-levels", severity, "defaults"),
		bound(named, wire.SeverityWarning, "named"),
		switchedOff(off, "off"),
	}}}
}

func builtLevels(t *testing.T, req wire.BuildRequest) map[string]string {
	t.Helper()
	res, err := (Oasdiff{}).Build(req)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for line := range strings.Lines(res.Files[0].Text) {
		f := strings.Fields(line)
		if len(f) != 2 || out[f[0]] != "" {
			t.Fatalf("the built file holds the line %q", line)
		}
		out[f[0]] = f[1]
	}
	return out
}

// TestTheEntryKeepsEveryDefault: with the entry bound, a check no binding names has its default and a check a binding
// names has the binding's level, off too. An info rule is written at info, which is its default.
func TestTheEntryKeepsEveryDefault(t *testing.T) {
	for severity, errors := range map[wire.Severity]string{wire.SeverityError: "err", wire.SeverityWarning: "warn"} {
		got := builtLevels(t, wire.BuildRequest{Packages: defaultsAsked(severity)})
		for rule, level := range releaseLevels(t) {
			want := level
			switch {
			case rule == named:
				want = "warn"
			case rule == off:
				want = "none"
			case level == "err":
				want = errors
			}
			if got[rule] != want {
				t.Errorf("bound at %s: %s is %q in the built file, want %q", severity, rule, got[rule], want)
			}
		}
		if got["default-levels"] != "" {
			t.Errorf("the entry is written as a rule of oasdiff's")
		}
	}
}

// TestACheckABindingNamesHasNoDefault: a named check whose rule is left out, or at report, is none.
func TestACheckABindingNamesHasNoDefault(t *testing.T) {
	for name, req := range map[string]wire.BuildRequest{
		"left out":  {LeftOut: []wire.RuleLeftOut{{Rule: "named"}}},
		"at report": {Level: []wire.RuleLevel{{Rule: "named", Level: wire.SetReport}}},
	} {
		req.Packages = defaultsAsked(wire.SeverityError)
		if got := builtLevels(t, req)[named]; got != "none" {
			t.Errorf("%s: %s is %q, want none", name, named, got)
		}
	}
}

// TestWithTheEntryNotLiveTheFileIsAsWithoutIt: the entry left out, at report or switched off changes no line.
func TestWithTheEntryNotLiveTheFileIsAsWithoutIt(t *testing.T) {
	without := builtLevels(t, wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: defaultsAsked(wire.SeverityError)[0].Entries[1:]}}})
	gone := defaultsAsked(wire.SeverityError)
	gone[0].Entries[0] = switchedOff("default-levels", "defaults")
	for name, req := range map[string]wire.BuildRequest{
		"left out":     {Packages: defaultsAsked(wire.SeverityError), LeftOut: []wire.RuleLeftOut{{Rule: "defaults"}}},
		"at report":    {Packages: defaultsAsked(wire.SeverityError), Level: []wire.RuleLevel{{Rule: "defaults", Level: wire.SetReport}}},
		"switched off": {Packages: gone},
	} {
		got := builtLevels(t, req)
		for rule := range releaseLevels(t) {
			if got[rule] != without[rule] {
				t.Errorf("%s: %s is %q, and %q without the entry", name, rule, got[rule], without[rule])
			}
		}
	}
}

// compared is compare of the project's own lines against the entry bound at error, with built as the built file.
func compared(t *testing.T, own, built string) wire.CompareResponse {
	t.Helper()
	req := wire.CompareRequest{Packages: defaultsAsked(wire.SeverityError), Own: []wire.File{ownLines(own)}}
	if built != "" {
		req.Built = []wire.File{{Path: builtName, Data: wire.Bytes{Data: []byte(built)}}}
	}
	res, err := (Oasdiff{}).Compare(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func shownLine(l wire.CompareLine) string {
	b, err := json.Marshal([]any{l.Line, l.Rule, l.Verdict, l.Ours, l.Theirs, l.Looser})
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// TestCompareHoldsTheDefaults: a project that lowers a default is weaker, and the line names the check, its file and
// its value; one that raises or keeps a default is not weaker.
func TestCompareHoldsTheDefaults(t *testing.T) {
	levels := releaseLevels(t)
	warns := ""
	for _, rule := range sortedKeys(levels) {
		if levels[rule] == "warn" {
			warns = rule
			break
		}
	}
	if levels[raised] != "info" || levels["api-path-removed-before-sunset"] != "err" {
		t.Fatalf("the release's levels are not what this test takes them for")
	}
	res := compared(t, "api-path-removed-before-sunset warn\n"+warns+" none\n"+raised+" err\n"+"api-security-removed err\n", "")
	var got []string
	for _, l := range res.Lines {
		if l.File != ownFile {
			t.Errorf("a line of %q", l.File)
		}
		got = append(got, shownLine(l))
	}
	want := []string{
		`[1,"defaults","weaker",{"api-path-removed-before-sunset":"err"},{"api-path-removed-before-sunset":"warn"},true]`,
		`[3,"defaults","stricter",{"` + raised + `":"info"},{"` + raised + `":"err"},false]`,
		`[4,"defaults","covered",{"api-security-removed":"err"},{"api-security-removed":"err"},null]`,
		`[2,"defaults","weaker",{"` + warns + `":"warn"},{"` + warns + `":"none"},true]`,
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestCompareSaysADefaultItCannotRead: a level the plugin can't read leaves the file unread, and nothing of it is held.
func TestCompareSaysADefaultItCannotRead(t *testing.T) {
	res := compared(t, "api-security-removed err\napi-path-removed-before-sunset off\n", "")
	if len(res.Unread) != 1 || res.Unread[0].File != ownFile || !strings.Contains(res.Unread[0].Why, `"off"`) || len(res.Lines) != 0 {
		t.Errorf("unread %+v, lines %+v", res.Unread, res.Lines)
	}
}

// TestCompareMissesADefaultOnce: a built file without the defaults is missing the entry's rule, once.
func TestCompareMissesADefaultOnce(t *testing.T) {
	res := compared(t, "", named+" warn\n")
	var got []string
	for _, m := range res.Missing {
		got = append(got, m.Rule)
	}
	if !slices.Equal(got, []string{"defaults"}) {
		t.Errorf("missing %q, want the entry's rule once", got)
	}
	whole, err := (Oasdiff{}).Build(wire.BuildRequest{Packages: defaultsAsked(wire.SeverityError)})
	if err != nil {
		t.Fatal(err)
	}
	if res := compared(t, "", whole.Files[0].Text); len(res.Missing) != 0 {
		t.Errorf("the built file itself is missing %+v", res.Missing)
	}
}

// TestTheRecordedDefaultsFileIsTheBuild: the severity levels file the hosted case gives oasdiff is what the plugin
// builds with the entry bound. The case's break is a check no binding of the obvious ones names, so only its default
// reports it.
func TestTheRecordedDefaultsFileIsTheBuild(t *testing.T) {
	res, err := (Oasdiff{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{
		bound("default-levels", wire.SeverityError, "service.contract.2"),
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(bundle, "testdata", "record", "oasdiff-default-levels.txt")
	if *update {
		if err := os.WriteFile(file, []byte(res.Files[0].Text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	held, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(held) != res.Files[0].Text {
		t.Error("testdata/record/oasdiff-default-levels.txt is not what the build writes; run with -update and read the diff")
	}
}

func built(t *testing.T, req wire.BuildRequest) wire.BuildResponse {
	t.Helper()
	res, err := (Oasdiff{}).Build(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// TestEntriesReadTheEntryBack: gragas knows an entry of a binding by its key, so entries of a file built with the entry
// on lists it at the level it was bound at, and of a file without it does not.
func TestEntriesReadTheEntryBack(t *testing.T) {
	alone := func(severity wire.Severity) []wire.BuildPackage {
		return []wire.BuildPackage{{Entries: defaultsAsked(severity)[0].Entries[:1]}}
	}
	for name, c := range map[string]struct {
		packages []wire.BuildPackage
		severity wire.Severity
	}{
		"alone":                {alone(wire.SeverityError), wire.SeverityError},
		"alone, a warning":     {alone(wire.SeverityWarning), wire.SeverityWarning},
		"beside named":         {defaultsAsked(wire.SeverityError), wire.SeverityError},
		"beside named, a warn": {defaultsAsked(wire.SeverityWarning), wire.SeverityWarning},
		"without it":           {[]wire.BuildPackage{{Entries: defaultsAsked(wire.SeverityError)[0].Entries[1:]}}, ""},
	} {
		text := built(t, wire.BuildRequest{Packages: c.packages}).Files[0].Text
		res, err := (Oasdiff{}).Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(builtName, text)}, ran(0, "[]", "")), Target: target})
		if err != nil {
			t.Fatal(err)
		}
		var got []wire.Entry
		for _, e := range res.Entries {
			if e.Key == "default-levels" {
				got = append(got, e)
			}
		}
		if c.severity == "" && len(got) != 0 || c.severity != "" && (len(got) != 1 || !got[0].On || got[0].Severity != c.severity) {
			t.Errorf("%s: entries answers %+v for default-levels, want severity %q", name, got, c.severity)
		}
	}
}

// TestAFindingAtItsDefaultIsTheEntrysToo: gragas counts a finding for a binding by its key, so where the file has the
// entry on, a change of a check at its default is reported under default-levels too.
func TestAFindingAtItsDefaultIsTheEntrysToo(t *testing.T) {
	report := `[{"id":"api-security-removed","text":"a","level":3},{"id":"api-path-removed-before-sunset","text":"b","level":2},` +
		`{"id":"` + raised + `","text":"c","level":3}]`
	spec := "openapi: 3.0.3\npaths: {/a: {get: {}}}\n"
	keys := func(levels string) []string {
		res, err := (Oasdiff{}).Findings(wire.FindingsRequest{Gathered: gathered([]wire.Config{conf(builtName, levels)},
			read("api.yaml", spec+"---\n"+spec), ran(0, report, "")), Fixtures: []string{"api.yaml"}})
		if err != nil || !res.Ran {
			t.Fatalf("findings: %v, %s", err, res.Why)
		}
		var out []string
		for _, f := range res.Findings {
			out = append(out, f.Key+" "+string(f.Severity))
		}
		return out
	}
	entry := built(t, wire.BuildRequest{Packages: defaultsAsked(wire.SeverityError),
		Own: []wire.File{ownLines("api-path-removed-before-sunset warn\n" + raised + " err\n")}}).Files[0].Text
	want := []string{"api-security-removed error", "default-levels error", "api-path-removed-before-sunset warning", raised + " error"}
	if got := keys(entry); !slices.Equal(got, want) {
		t.Errorf("with the entry: %q, want %q", got, want)
	}
	want = []string{"api-security-removed error", "api-path-removed-before-sunset warning", raised + " error"}
	if got := keys("api-security-removed err\n"); !slices.Equal(got, want) {
		t.Errorf("without it: %q, want %q", got, want)
	}
}

// TestCompareMissesNothingOfANamedCheckTakenOut: gragas gives compare the packages without the entry of a check whose
// rule is left out or at report, and the file it built has that check at none. The entry is on in it all the same.
func TestCompareMissesNothingOfANamedCheckTakenOut(t *testing.T) {
	for name, req := range map[string]wire.BuildRequest{
		"left out":  {LeftOut: []wire.RuleLeftOut{{Rule: "named"}}},
		"at report": {Level: []wire.RuleLevel{{Rule: "named", Level: wire.SetReport}}},
	} {
		req.Packages = defaultsAsked(wire.SeverityError)
		text := built(t, req).Files[0].Text
		all := defaultsAsked(wire.SeverityError)[0].Entries
		res, err := (Oasdiff{}).Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{all[0], all[2]}}},
			Built:    []wire.File{{Path: builtName, Data: wire.Bytes{Data: []byte(text)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Missing) != 0 {
			t.Errorf("%s: missing %+v", name, res.Missing)
		}
	}
}

// TestAFolderThatLosesADefaultIsTold: one file serves every folder, so a check one folder switches off is off in a
// folder that only has the entry, and the answer says so.
func TestAFolderThatLosesADefaultIsTold(t *testing.T) {
	res := built(t, wire.BuildRequest{Packages: []wire.BuildPackage{
		{Folder: "a", Entries: []wire.BuildEntry{switchedOff(off, "off")}},
		{Folder: "b", Entries: []wire.BuildEntry{bound("default-levels", wire.SeverityError, "defaults")}},
	}})
	var got []wire.NotDone
	for _, n := range res.NotDone {
		if n.Rule == "defaults" && slices.Equal(n.Folders, []string{"b"}) && strings.Contains(n.Why, off) {
			got = append(got, n)
		}
	}
	if len(got) != 1 {
		t.Errorf("not done %+v, want one row of the entry's rule for b that names %s", res.NotDone, off)
	}
}
