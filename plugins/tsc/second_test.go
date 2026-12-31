package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangedValueReachesTheEntriesOfItsRule: a change is for one rule. An entry that does not hold it keeps its
// value, a rule that shares the option is named, and so is a change no entry holds.
func TestAChangedValueReachesTheEntriesOfItsRule(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "noImplicitReturns", Target: "source", Severity: wire.SeverityError, Value: wire.Value("true"), Rules: rules}}
	}
	build := func(rule string, folders []string, packages ...wire.BuildPackage) (texts, missed []string) {
		t.Helper()
		got, err := Tsc{p}.Build(wire.BuildRequest{
			ToolVersion: "6.0.3", Packages: packages,
			Changed: []wire.RuleChange{{Rule: rule, Key: "noImplicitReturns", Target: "source", Value: wire.Value("false"), Folders: folders}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range got.Files {
			texts = append(texts, f.Text)
		}
		for _, n := range got.NotDone {
			missed = append(missed, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
		}
		return texts, missed
	}
	const on, off = `"noImplicitReturns": true`, `"noImplicitReturns": false`

	texts, missed := build("one", nil, wire.BuildPackage{Folder: "a", Entries: []wire.BuildEntry{entry("one")}}, wire.BuildPackage{Folder: "b", Entries: []wire.BuildEntry{entry("two")}})
	if !strings.Contains(texts[0], off) || !strings.Contains(texts[1], on) || len(missed) != 0 {
		t.Errorf("an entry of another rule: %q\n%s", missed, texts)
	}
	texts, missed = build("one", nil, wire.BuildPackage{Folder: "a", Entries: []wire.BuildEntry{entry("one", "two")}})
	if !strings.Contains(texts[0], off) || !slices.Equal(missed, []string{"two change a"}) {
		t.Errorf("a rule that shares the option: %q", missed)
	}
	texts, missed = build("none", nil, wire.BuildPackage{Folder: "a", Entries: []wire.BuildEntry{entry("one")}})
	if !strings.Contains(texts[0], on) || !slices.Equal(missed, []string{"none change-folder "}) {
		t.Errorf("a change no entry holds: %q", missed)
	}
	_, missed = build("one", []string{"a/in"}, wire.BuildPackage{Folder: "a", Entries: []wire.BuildEntry{entry("one")}}, wire.BuildPackage{Folder: "a/in", Entries: []wire.BuildEntry{entry("one")}})
	if !slices.Contains(missed, "one exempt a/in") {
		t.Errorf("a changed inner package is not held apart, and nobody is told: %q", missed)
	}
}

// TestAChangeAsksForNoMoreThanItNames: another rule's change for another folder does not ask for this one, and a rule
// left out takes no change to the rule beside it.
func TestAChangeAsksForNoMoreThanItNames(t *testing.T) {
	t.Parallel()
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const option = "noImplicitReturns"
	change := func(rule string, folders ...string) wire.RuleChange {
		return wire.RuleChange{Rule: rule, Key: option, Target: "source", Value: wire.Value("false"), Folders: folders}
	}
	entry := func(rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: option, Target: "source", Severity: wire.SeverityError, Value: wire.Value("true"), Rules: rules}}
	}
	build := func(changes []wire.RuleChange, left ...wire.RuleLeftOut) (string, []string) {
		t.Helper()
		got, err := Tsc{p}.Build(wire.BuildRequest{
			ToolVersion: "6.0.3", Packages: []wire.BuildPackage{{Folder: "a", Entries: []wire.BuildEntry{entry("one", "two")}}},
			Changed: changes, LeftOut: left,
		})
		if err != nil {
			t.Fatal(err)
		}
		var named []string
		for _, n := range got.NotDone {
			if n.What == "change" {
				named = append(named, n.Rule+" "+strings.Join(n.Folders, ","))
			}
		}
		return got.Files[0].Text, named
	}

	if _, named := build([]wire.RuleChange{change("one"), change("two", "b")}); !slices.Equal(named, []string{"two a"}) {
		t.Errorf("the same change for another folder: %q", named)
	}
	text, named := build([]wire.RuleChange{change("one")}, wire.RuleLeftOut{Rule: "one"})
	if !strings.Contains(text, `"`+option+`": true`) || len(named) != 0 {
		t.Errorf("a change for a rule that is left out: %q\n%s", named, text)
	}
}

// TestTheSecondFileHoldsNoWordThatIsNotAValue: a value that tsc would split, read as an option, or act on is named under
// not_done and is on no command line, whether it stands on a rule at report or waits in shown.
func TestTheSecondFileHoldsNoWordThatIsNotAValue(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	build := func(key, value string, waits bool) wire.BuildResponse {
		e := wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{"r"}}
		req := wire.BuildRequest{ToolVersion: "6.0.3", Mark: "m"}
		if waits {
			e.Value = wire.Value("false")
			req.Shown = []wire.RuleChange{{Rule: "r", Key: key, Target: "source", Value: wire.Value(value)}}
		} else {
			req.Level = []wire.RuleLevel{{Rule: "r", Level: wire.SetReport}}
		}
		req.Packages = []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: e}}}}
		got, err := Tsc{p}.Build(req)
		if err != nil {
			t.Fatalf("%s %s (waits %v): %v", key, value, waits, err)
		}
		return got
	}
	for _, c := range []struct {
		key, value string
		shownOnly  bool // Build refuses the entry itself
	}{
		{key: "jsxImportSource", value: `"a\u000b--generateTrace\u000bout"`},
		{key: "jsxImportSource", value: `"a\fb"`},
		{key: "jsxImportSource", value: `"a\u0000b"`},
		{key: "jsxImportSource", value: `"a\tb"`},
		{key: "jsxImportSource", value: `"a\"b"`},
		{key: "jsxImportSource", value: `" --watch"`},
		{key: "jsxImportSource", value: `"null"`},
		{key: "types", value: `["--init"]`},
		{key: "types", value: `["node", " --watch"]`},
		{key: "types", value: `["null"]`},
		{key: "types", value: `"node"`},
		{key: "strict", value: `"--init"`},
		{key: "strict", value: `"@some/file"`},
		{key: "strict", value: `"true"`},
		{key: "maxNodeModuleJsDepth", value: `"1"`},
		{key: "target", value: `true`},
		{key: "init", value: `true`},
		{key: "version", value: `true`},
		{key: "all", value: `true`},
		{key: "project", value: `"x"`},
		{key: "noEmit", value: `false`},
		{key: "noCheck", value: `false`},
		{key: "noCheck", value: `true`, shownOnly: true},
		{key: "generateTrace", value: `false`},
		{key: "generateCpuProfile", value: `false`},
		{key: "tsBuildInfoFile", value: `"x"`, shownOnly: true},
	} {
		for _, waits := range []bool{false, true} {
			if c.shownOnly && !waits {
				continue
			}
			got := build(c.key, c.value, waits)
			for _, f := range got.Files {
				if f.Role == wire.RoleShown {
					t.Errorf("%s %s (waits %v): the second file holds %q", c.key, c.value, waits, f.Text)
				}
			}
			if !slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.Rule == "r" && n.What == "level-report" }) ||
				slices.ContainsFunc(got.NotDone, func(n wire.NotDone) bool { return n.What == "change" }) {
				t.Errorf("%s %s (waits %v): not_done does not name it: %+v", c.key, c.value, waits, got.NotDone)
			}
		}
	}
	for key, c := range map[string]struct{ value, word string }{
		"jsxImportSource":      {`"@emotion/react"`, "@emotion/react"},
		"types":                {`["@types/x", "node"]`, "@types/x,node"},
		"maxNodeModuleJsDepth": {`2`, "2"},
		"outDir":               {`"a b"`, `"a b"`},
	} {
		got := build(key, c.value, false)
		if !slices.ContainsFunc(got.Files, func(f wire.BuiltFile) bool {
			return f.Role == wire.RoleShown && strings.Contains(f.Text, " --"+key+" "+c.word+" ")
		}) {
			t.Errorf("%s %s is not on the command line: %+v", key, c.value, got.Files)
		}
	}
}
