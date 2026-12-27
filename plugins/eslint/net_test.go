package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleThatIsOffForSomeFilesIsNotJudged: no probe answers what such a pattern names, so the rule gets a line that
// names it and gives no looser.
func TestARuleThatIsOffForSomeFilesIsNotJudged(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	exit := 0
	printed := wire.Result{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(`{"rules":{"no-debugger":[2]}}`)}}
	ban := packageEntry{PresetEntry: wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"debug"}}}
	judged := func(object string) bool {
		got := e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Packages:    []packageEntries{{Folder: "", Entries: []packageEntry{ban}}},
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n  " + object + ",\n];\n")}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Printed:     map[string][]wire.Result{"": {printed}},
		})
		for _, line := range got.Lines {
			if line.Rule == "debug" && line.Verdict != verdictCovered && line.Looser == nil {
				return false
			}
		}
		return true
	}
	const off = `rules: { "no-debugger": "off" }`
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], ` + off + ` }`,
		`{ files: ["src/**/legacy/**"], rules: { "no-debugger": 0 } }`,
		`{ files: ["**/*.test.ts"], rules: { 'no-debugger': ["warn"] } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": level } }`,
		`{ files: ["**/*.test.ts"], extends: [{ ` + off + ` }] }`,
		`{ files: tests, ` + off + ` }`,
		`{ files, ` + off + ` }`,
		`{ ["fi" + "les"]: ["a/**"], ` + off + ` }`,
		"{ files: [`${dir}/**`], " + off + " }",
	} {
		if judged(object) {
			t.Errorf("no line says the rule is not judged: %s", object)
		}
	}
	for _, object := range []string{
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": "error" } }`,
		`{ files: ["**/*.test.ts"], rules: { "no-debugger": [2, {}] } }`,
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
