package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestZonesKeepAWrittenBasePath: a basePath a person wrote is kept, by the build and by the read, and a value with no
// zones gets none. Risk: the zones are read from another folder than the one named.
func TestZonesKeepAWrittenBasePath(t *testing.T) {
	for value, want := range map[string]string{
		`["error",{"zones":[]}]`:                  `["error",{"basePath":"gragas:root","zones":[]}]`,
		`["error",{"zones":[],"basePath":"src"}]`: `["error",{"zones":[],"basePath":"src"}]`,
		`["error"]`:    `["error"]`,
		`["error",{}]`: `["error",{}]`,
		`"off"`:        `"off"`,
	} {
		got, err := rooted(json.RawMessage(value))
		if err != nil || string(got) != want {
			t.Errorf("%s: %s %v, want %s", value, got, err, want)
		}
	}
	written := wire.Value(`{"basePath":"/p/.gragas/presets/eslint/../../..","zones":[]}`)
	entries := []wire.Entry{
		{Key: zonesRule, Options: written, Except: []wire.Except{{Options: written}}},
		{Key: zonesRule, Options: wire.Value(`{"basePath":"/p/src","zones":[]}`)},
	}
	if err := unrooted(entries, ""); err != nil {
		t.Fatal(err)
	}
	for i, got := range []wire.Value{entries[0].Options, entries[0].Except[0].Options, entries[1].Options} {
		want := []string{`{"zones":[]}`, `{"zones":[]}`, `{"basePath":"/p/src","zones":[]}`}[i]
		if string(got) != want {
			t.Errorf("%d: %s, want %s", i, got, want)
		}
	}
}

// TestAPathOfTheProjectsOwnIsNotReadAsTheBuiltFiles: only the built file's folder stands three folders below the
// root, so any other path with those steps leaves the project. Risk: a config moves the zones or the stylesheet out of
// the project, and compare calls the rule held.
func TestAPathOfTheProjectsOwnIsNotReadAsTheBuiltFiles(t *testing.T) {
	const atRoot, windows = "/p/.gragas/presets/eslint/../../..", `C:\\p\\.gragas\\presets\\eslint/../../..`
	const tailwind = tailwindPrefix + "no-unknown-classes"
	zones := func(base string) string { return `{"basePath":"` + base + `","zones":[{"from":"./a","target":"./b"}]}` }
	style := func(at string) string { return `{"entryPoint":"` + at + `"}` }
	for name, c := range map[string]struct {
		key, options, built, theirs string
		covered                     bool
	}{
		"the built zones":          {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones(atRoot), true},
		"the built zones, Windows": {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(windows), zones(windows), true},
		"a relative basePath":      {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones("./../../.."), false},
		"another absolute one":     {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones("/srv/a/../../.."), false},
		"a folder named so":        {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones("x/.gragas/presets/eslint/../../.."), false},
		"another root's":           {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones("/x/.gragas/presets/eslint/../../.."), false},
		"a folder below the root":  {zonesRule, `{"zones":[{"from":"./a","target":"./b"}]}`, zones(atRoot), zones("/p/sub/.gragas/presets/eslint/../../.."), false},
		"another root's sheet":     {tailwind, style("styles/app.css"), style(atRoot + "/styles/app.css"), style("/x/.gragas/presets/eslint/../../../styles/app.css"), false},
		"the built stylesheet":     {tailwind, style("styles/app.css"), style(atRoot + "/styles/app.css"), style(atRoot + "/styles/app.css"), true},
		"a relative stylesheet":    {tailwind, style("styles/app.css"), style(atRoot + "/styles/app.css"), style("./../../../styles/app.css"), false},
	} {
		packages := []packageEntries{{Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: c.key, Target: "source", Severity: wire.SeverityError, Options: json.RawMessage(c.options), Rules: []string{"held"}}}}}}
		built := builtOf(t, "", packages...)
		config := "import preset from \"" + builtTarget + "\";\n\nexport default [...preset];\n"
		out, err := buildPlugin(t).Compare(wire.CompareRequest{
			ToolVersion:  "10.16.0",
			Packages:     packages,
			Built:        []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
			Own:          []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
			Results:      planned(t, builtPath, config, built, `{"`+c.key+`":[2,`+c.theirs+`]}`),
			BuiltResults: planned(t, builtRead, built, built, `{"`+c.key+`":[2,`+c.built+`]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			got = append(got, l.Rule+" "+string(l.Verdict))
		}
		// A rule held as the built file has it has no line at all.
		held := !slices.ContainsFunc(got, func(l string) bool { return l != "held covered" }) && len(out.Missing)+len(out.Unread) == 0
		if held != c.covered {
			t.Errorf("%s: compare = %q, unread %v, missing %+v, unseen %v, want covered %v", name, got, out.Unread, out.Missing, out.Unseen, c.covered)
		}
	}
}

// TestOnlyTheBuiltFilesOwnBasePathIsPassedOver: the same words in the project's config move a folder, or may.
// Risk: the note that they are not followed falls away.
func TestOnlyTheBuiltFilesOwnBasePathIsPassedOver(t *testing.T) {
	text := []byte("export default [{ " + writtenMember + ", rules: {} }];\n")
	for path, want := range map[string]bool{builtPath: true, builtRead: false} {
		got := unseen([]wire.Config{{Path: path, Data: &wire.Bytes{Data: text}}})
		if slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "basePath") }) != want {
			t.Errorf("%s: unseen = %q, want basePath %v", path, got, want)
		}
	}
}

// TestAnEntryThatHoldsAMarkIsRefused: the build writes JavaScript in place of a mark. Risk: a rule forbids another
// word than the rule book says, or the config does not load.
func TestAnEntryThatHoldsAMarkIsRefused(t *testing.T) {
	for name, e := range map[string]wire.PresetEntry{
		"in options":     {Key: "id-denylist", Options: json.RawMessage(`"gragas:root"`)},
		"in a value":     {Key: "no-restricted-syntax", Value: json.RawMessage(`"gragas:stylesheet/x"`)},
		"inside a text":  {Key: tailwindPrefix + "no-unknown-classes", Options: json.RawMessage(`{"entryPoint":"a\"gragas:root/b"}`)},
		"written apart":  {Key: "id-denylist", Options: json.RawMessage(`"gragas\u003aroot"`)},
		"as a key, deep": {Key: "no-restricted-imports", Options: json.RawMessage(`{"paths":[{"gragas:root":1}]}`)},
	} {
		e.Target, e.Severity = "source", wire.SeverityError
		err := refuseNoPlace([]wire.PresetEntry{e})
		if err == nil || !strings.Contains(err.Error(), e.Key+" holds gragas:") {
			t.Errorf("%s: %v, want a refusal that names %s and the mark", name, err, e.Key)
		}
	}
}
