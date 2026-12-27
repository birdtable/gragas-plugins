package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestEntriesSayARuleOffForSomeFilesIsNotJudged: no probe answers what such a pattern names, so the rule's options name it,
// and check calls a rule with options the rule book does not write not judged.
func TestEntriesSayARuleOffForSomeFilesIsNotJudged(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}})
	judged := func(object string) bool {
		entries, _ := readOver(t, built, ", "+object)
		on := false
		for _, e := range entries {
			if e.Key != defaultExportRule {
				continue
			}
			on = true
			if strings.Contains(string(e.Options), "scope.notJudgedFor") {
				return false
			}
		}
		if !on {
			t.Fatalf("no entry of the rule: %s", object)
		}
		return true
	}
	const off = `rules: { "import-x/no-default-export": "off" }`
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], ` + off + ` }`,
		`{ files: ["src/**/legacy/**"], rules: { "import-x/no-default-export": 0 } }`,
		`{ files: ["**/*.test.ts"], rules: { 'import-x/no-default-export': ["warn"] } }`,
		`{ files: ["**/*.test.ts"], rules: { "import-x/no-default-export": level } }`,
		`{ files: ["**/*.test.ts"], extends: [{ ` + off + ` }] }`,
		`{ files: tests, ` + off + ` }`,
		`{ files, ` + off + ` }`,
		`{ ["fi" + "les"]: ["a/**"], ` + off + ` }`,
		`{ files: ["**/*.test.ts"], rules: { "import-x/no-default-export": ["error", { allow: true }] } }`,
		"{ files: [`${dir}/**`], " + off + " }",
	} {
		if judged(object) {
			t.Errorf("no member says the rule is not judged: %s", object)
		}
	}
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], rules: { "import-x/no-default-export": "error" } }`,
		`{ files: ["**/*.test.ts"], rules: { "import-x/no-default-export": [2, {}] } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-alert": "off" } }`,
		`{ files: ["src/**"], ` + off + ` }`,
		`{ ` + off + ` }, { files: ["**/*.test.ts"], rules: {} }`,
		`{ ignores: ["**/*.gen.ts"] }, { ` + off + ` }`,
		`{ settings: { files: tests }, ` + off + ` }`,
	} {
		if !judged(object) {
			t.Errorf("the rule is said not to be judged: %s", object)
		}
	}
}

// TestOptionsSetOtherwiseForSomeFilesAreNotJudged: a rule at the root's severity with other options, in a folder or for
// TypeScript files, is named under the member, however the project's config says it. What the built file itself sets
// apart, in a project that adds nothing to it, is not.
func TestOptionsSetOtherwiseForSomeFilesAreNotJudged(t *testing.T) {
	lines := func(most string, files []string) packageEntry {
		return ofPackage("max-lines", wire.Value(most), files, []string{"size"})
	}
	one := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{lines("300", nil)}})
	byFolder := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{lines("300", nil)}}, packageEntries{Folder: "src/legacy", Entries: []packageEntry{lines("5000", nil)}})
	byKind := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{lines("5000", []string{"**/*.ts"})}})
	for _, c := range []struct{ name, built, own, apart, named string }{
		{"a folder", one, `, { files: ["src/legacy/**"], rules: { "max-lines": ["error", { max: 5000 }] } }`, "src/legacy/", "src/legacy/"},
		{"TypeScript files", one, `, { files: ["**/*.ts"], rules: { "max-lines": ["error", { max: 5000 }] } }`, ".ts", "**/*.ts"},
		{"rules by a name", one, `, { files: ["src/legacy/**"], rules: legacyRules }`, "src/legacy/", "src/legacy/"},
		{"an object taken in", one, `, { files: ["src/legacy/**"], extends: [legacy] }`, "src/legacy/", "src/legacy/"},
		{"the built file alone, a folder", byFolder, ``, "src/legacy/", ""},
		{"the built file alone, TypeScript files", byKind, ``, ".ts", ""},
	} {
		entries, probed := readPrinting(t, c.built, c.own, func(probe string) string {
			if strings.HasPrefix(probe, c.apart) || c.apart == ".ts" && strings.HasSuffix(probe, ".ts") {
				return `{"rules":{"max-lines":[2,{"max":5000}]}}`
			}
			return `{"rules":{"max-lines":[2,{"max":300}]}}`
		})
		if !slices.ContainsFunc(probed, func(p string) bool {
			return strings.HasPrefix(p, c.apart) || c.apart == ".ts" && strings.HasSuffix(p, ".ts")
		}) {
			t.Fatalf("%s: no probe stands where the print differs: %v", c.name, probed)
		}
		at := slices.IndexFunc(entries, func(e wire.Entry) bool { return e.Key == "max-lines" })
		if at < 0 {
			t.Fatalf("%s: no entry of the rule", c.name)
		}
		var options map[string]any
		if err := json.Unmarshal(append([]byte{}, entries[at].Options...), &options); err != nil {
			t.Fatalf("%s: %v in %s", c.name, err, entries[at].Options)
		}
		named, _ := options["scope.notJudgedFor"].([]any)
		switch {
		case c.named == "" && named != nil:
			t.Errorf("%s: said not to be judged: %v", c.name, named)
		case c.named != "" && !slices.Contains(named, any(c.named)):
			t.Errorf("%s: want %s under the member, got %s", c.name, c.named, entries[at].Options)
		}
	}
}
