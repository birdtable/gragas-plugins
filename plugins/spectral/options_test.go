package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const named = `{"given":"$.paths.*~","then":{"function":"casing"}}`

// cased is a package with one declared rule, its definition and its options.
func cased(folder, value, options string) wire.BuildPackage {
	return wire.BuildPackage{Folder: folder, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
		Key: "path-casing", Severity: wire.SeverityError, Value: wire.Value(value), Options: wire.Value(options), Rules: []string{"r.case"},
	}}}}
}

// The entry's options are the declared rule's functionOptions, over the rulebook's definition or a changed one.
func TestBuildWritesAnEntrysOptions(t *testing.T) {
	changed := `{"given":"$.tags[*].name","then":{"function":"casing"}}`
	for name, c := range map[string]struct{ value, options, given string }{
		"camel":                {named, `{"type":"camel"}`, `"$.paths.*~"`},
		"kebab":                {named, `{"type":"kebab","disallowDigits":true}`, `"$.paths.*~"`},
		"a changed definition": {changed, `{"type":"snake"}`, `"$.tags[*].name"`},
	} {
		res, err := (Spectral{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{cased("", c.value, c.options)}})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		rules, err := parse(res.Files[0].Text)
		if err != nil {
			t.Fatal(err)
		}
		then, _ := rules["path-casing"].value["then"].(map[string]any)
		options, _ := then["functionOptions"].(map[string]any)
		got, err := value(options)
		want, _ := value(mustObject(t, c.options))
		if err != nil || string(got) != string(want) || !strings.Contains(res.Files[0].Text, c.given) {
			t.Errorf("%s: %s, %v\n%s", name, got, err, res.Files[0].Text)
		}
	}
}

func TestBuildRefusesOptions(t *testing.T) {
	entry := func(key, value, options string) wire.BuildPackage {
		p := cased("", value, options)
		p.Entries[0].Key = key
		return p
	}
	const camel = `{"type":"camel"}`
	for name, c := range map[string]struct {
		pkg  wire.BuildPackage
		says string
	}{
		"a rule of spectral:oas":    {entry("info-contact", "", camel), "info-contact"},
		"a rule spectral reports":   {entry(parser, "", camel), "no options"},
		"a then of several steps":   {entry("path-casing", `{"given":"$","then":[{"function":"casing"}]}`, camel), "options of path-casing belong to one step"},
		"a definition with its own": {entry("path-casing", `{"given":"$","then":{"function":"casing","functionOptions":{"type":"flat"}}}`, camel), "path-casing would take the place of others"},
		"no mapping":                {entry("path-casing", named, `"camel"`), "options of path-casing are no mapping"},
		"no casing of spectral's":   {entry("path-casing", named, `{"type":"Camel"}`), "flat, camel, pascal, kebab, cobol, snake, macro"},
		"no casing named":           {entry("path-casing", named, `{"type":null}`), "flat, camel, pascal, kebab, cobol, snake, macro"},
		"a change to a word":        {entry("path-casing", `"kebab"`, camel), "its value is its definition"},
	} {
		_, err := (Spectral{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{c.pkg}})
		e, ok := err.(*wire.Error)
		if !ok || !strings.Contains(e.Message, c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

// A folder that asks for another casing than the root's gets the root's, and that is said.
func TestBuildSaysAFoldersOwnOptions(t *testing.T) {
	res, err := (Spectral{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{
		cased("", named, `{"type":"camel"}`), cased("web", named, `{"type":"kebab"}`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(res.NotDone, func(n wire.NotDone) bool { return n.Rule == "r.case" && slices.Equal(n.Folders, []string{"web"}) }) {
		t.Errorf("not done: %+v", res.NotDone)
	}
}

// Compare holds the project's own lines to the definition with the entry's options in it.
func TestCompareHoldsAnEntrysOptions(t *testing.T) {
	for name, c := range map[string]struct {
		lines string
		want  wire.Verdict
	}{
		"the severity it has":    {"rules:\n  path-casing: error\n", wire.VerdictCovered},
		"the casing it has":      {"rules:\n  path-casing:\n    then:\n      functionOptions:\n        type: camel\n", wire.VerdictCovered},
		"another casing":         {"rules:\n  path-casing:\n    then:\n      functionOptions:\n        type: kebab\n", wire.VerdictWeaker},
		"a separator more":       {"rules:\n  path-casing:\n    then:\n      functionOptions:\n        separator:\n          char: /\n", wire.VerdictWeaker},
		"the options taken away": {"rules:\n  path-casing:\n    then:\n      functionOptions: false\n", wire.VerdictWeaker},
		"a lower severity":       {"rules:\n  path-casing: warn\n", wire.VerdictWeaker},
	} {
		res, err := (Spectral{}).Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{cased("", named, `{"type":"camel"}`)},
			Own:      []wire.File{ownLinesOf(c.lines)},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Lines) != 1 || res.Lines[0].Verdict != c.want {
			t.Errorf("%s: lines %+v, unread %+v", name, res.Lines, res.Unread)
		}
	}
}

func mustObject(t *testing.T, text string) map[string]any {
	t.Helper()
	doc, err := readJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
