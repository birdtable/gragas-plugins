package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnEntryWithACheckerImportsTheRulebooksCode: a rule no package of the plugin's holds is registered from the folder
// its entry names, and what cannot be imported as one plugin is refused at its entry.
func TestAnEntryWithACheckerImportsTheRulebooksCode(t *testing.T) {
	code := &wire.Checker{Package: "our-rulebook", Folder: "checkers/eslint-plugin"}
	other := &wire.Checker{Package: "our-rulebook", Folder: "checkers/other"}
	entry := func(key string, checker *wire.Checker) packageEntry {
		e := ofPackage(key, nil, nil, []string{key})
		e.Checker = checker
		return e
	}
	build := func(packages ...packageEntries) (wire.BuildResponse, error) {
		return buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", Mark: "m", Packages: packages})
	}
	got, err := build(
		packageEntries{Folder: "a", Entries: []packageEntry{entry("rulebook/runtime-globals", code), entry("rulebook/registered-events", code)}},
		packageEntries{Folder: "b", Entries: []packageEntry{entry("rulebook/runtime-globals", code)}},
	)
	if err != nil {
		t.Fatal(err)
	}
	text := got.Files[0].Text
	line := "import { plugin as checker_rulebook } from \"our-rulebook/checkers/eslint-plugin/dist/plugin/index.js\";\n"
	if strings.Count(text, line) != 1 || !strings.Contains(text, "\"rulebook\": checker_rulebook") {
		t.Errorf("the built file does not register the checker once:\n%s", text)
	}
	if len(got.Requires) != 0 {
		t.Errorf("a checker is no package to install: %+v", got.Requires)
	}
	for _, c := range []struct {
		name     string
		packages []packageEntries
		path     string
	}{
		{"no checker", []packageEntries{{Entries: []packageEntry{entry("rulebook/x", code), entry("rulebook/y", nil)}}}, "/packages/0/entries/1/key"},
		{"two checkers", []packageEntries{{Folder: "a", Entries: []packageEntry{entry("rulebook/x", code)}}, {Folder: "b", Entries: []packageEntry{entry("rulebook/y", other)}}}, "/packages/1/entries/0/checker"},
		{"a registered prefix", []packageEntries{{Entries: []packageEntry{entry("import-x/no-cycle", code)}}}, "/packages/0/entries/0/checker"},
		{"a core rule", []packageEntries{{Entries: []packageEntry{entry("no-var", code)}}}, "/packages/0/entries/0/checker"},
	} {
		_, err := build(c.packages...)
		var refused *wire.Error
		if !errors.As(err, &refused) || refused.Path != c.path {
			t.Errorf("%s: %v, want a refusal at %s", c.name, err, c.path)
		}
	}
	needs, _ := manifest(t)["needs"].([]any)
	if !slices.Contains(needs, any("entry-checker")) {
		t.Errorf("needs is %v", needs)
	}
}

// TestParsedSignaturesStandsOnTypedFiles: the rule reads types. Risk: it reaches a file with no type information, and
// ESLint stops.
func TestParsedSignaturesStandsOnTypedFiles(t *testing.T) {
	e := ofPackage("rulebook/parsed-signatures", nil, nil, []string{"r.1"})
	e.Checker = &wire.Checker{Package: "our-rulebook", Folder: "checkers/eslint-plugin"}
	got, err := buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", Mark: "m", Packages: []packageEntries{{Entries: []packageEntry{e}}}})
	if err != nil {
		t.Fatal(err)
	}
	// The rule stands in an object of typed files that reads the project's types.
	text := got.Files[0].Text
	glob, service, rule := strings.Index(text, typedGlob), strings.Index(text, projectService), strings.Index(text, "\"rulebook/parsed-signatures\":")
	if glob < 0 || service < glob || rule < service {
		t.Errorf("the rule stands without types:\n%s", text)
	}
}
