package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareGivesAnotherNumberAsTheValue: where the value alone differs, each side is the value, which a project can
// keep; where severity differs too, or a line switches the rule off, both sides stay whole. Risk: a project is never
// offered to keep its own number, or is offered one that is not all that differs.
func TestCompareGivesAnotherNumberAsTheValue(t *testing.T) {
	packages := []packageEntries{{Folder: "", Entries: []packageEntry{
		ofPackage("max-lines", wire.Value("300"), nil, []string{"number"}),
		ofPackage("max-depth", wire.Value("3"), nil, []string{"severity-too"}),
		ofPackage("max-params", wire.Value("3"), nil, []string{"off"}),
	}}}
	const config = "export default [{ rules: {} }];\n"
	const rules = `{"max-lines":[2,500],"max-depth":[1,5],"max-params":[0]}`
	out, err := buildPlugin(t).Compare(wire.CompareRequest{
		ToolVersion: "10.16.0",
		Packages:    packages,
		Own:         []wire.File{{Path: "eslint.config.js", Data: wire.Bytes{Data: []byte(config)}}},
		Results:     planned(t, "eslint.config.js", config, "", rules),
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict)+" "+string(l.Ours)+" "+string(l.Theirs))
	}
	want := []string{
		`number weaker 300 500`,
		`severity-too weaker {"severity":"error","value":3} {"severity":"warning","value":5}`,
	}
	for _, m := range out.Missing {
		got = append(got, m.Rule+" missing")
	}
	// a rule switched off is held, so its line says so
	want = append(want, `off weaker {"severity":"error","value":3} {"severity":"off"}`)
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q\nmissing %v unread %v unseen %v", got, want, out.Missing, out.Unread, out.Unseen)
	}
}
