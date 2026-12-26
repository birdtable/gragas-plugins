package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestASecondConfigOfAFolderIsNamed: a folder's package is judged by one config, and each other one is named unread.
func TestASecondConfigOfAFolderIsNamed(t *testing.T) {
	zero := 0
	for name, c := range map[string]struct {
		own    []string
		unread string
	}{
		"tsconfig.json first":  {[]string{"a/tsconfig.json", "a/tsconfig.build.json"}, "a/tsconfig.build.json"},
		"tsconfig.json second": {[]string{"a/tsconfig.build.json", "a/tsconfig.json"}, "a/tsconfig.build.json"},
		"two others":           {[]string{"a/tsconfig.base.json", "a/tsconfig.build.json"}, "a/tsconfig.base.json"},
	} {
		req := wire.CompareRequest{Packages: []wire.BuildPackage{{Folder: "a"}}}
		for _, path := range c.own {
			req.Own = append(req.Own, wire.File{Path: path})
			req.Results = append(req.Results, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"compilerOptions":{}}`)}})
		}
		got, err := Tsc{}.Compare(req)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Unread) != 1 || got.Unread[0].File != c.unread {
			t.Errorf("%s: unread = %+v, want %s", name, got.Unread, c.unread)
		}
	}
}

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
