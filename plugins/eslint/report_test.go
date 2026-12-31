package main

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestReportCountsByRuleAndFile: a message counts under the rules of the entries of its key that hold its file, in the
// deepest package alone; a ban counts under its own name; a key with no entry is named.
func TestReportCountsByRuleAndFile(t *testing.T) {
	entry := func(key, rule string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Rules: []string{rule}}, Files: files}
	}
	off := entry("eqeqeq", "off-rule")
	off.Off = true
	packages := []wire.BuildPackage{
		{Entries: []wire.BuildEntry{entry("no-var", "root-var"), entry("eqeqeq", "root-eq")}},
		{Folder: "web", Entries: []wire.BuildEntry{
			entry("no-var", "web-var", "web/src/**"), off,
			entry("no-restricted-imports:paths", "layers"),
		}},
	}
	report := `[
	 {"filePath":"/p/a.js","messages":[{"ruleId":"no-var"},{"ruleId":"no-var"},{"ruleId":null,"message":"Unused"},{"ruleId":"complexity"}]},
	 {"filePath":"/p/web/src/b.js","messages":[{"ruleId":"no-var"},{"ruleId":"eqeqeq"},
	   {"ruleId":"no-restricted-imports","message":"'x' import is restricted from being used. [core/paths]"}]},
	 {"filePath":"/p/web/c.js","messages":[{"ruleId":"no-var"}]},
	 {"filePath":"/p/d.js","messages":[]}
	]`
	got, err := Eslint{}.Report(wire.ReportRequest{Root: "/p", Packages: packages, Report: wire.File{Data: wire.Bytes{Data: []byte(report)}}})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, c := range got.Counts {
		said = append(said, fmt.Sprintf("%s %s %d", c.Path, c.Rule, c.Count))
	}
	want := []string{"a.js root-var 2", "web/src/b.js layers 1", "web/src/b.js web-var 1"}
	if !slices.Equal(said, want) || !slices.Equal(got.Unknown, []string{"complexity"}) {
		t.Errorf("counts %q, unknown %q; want %q and complexity", said, got.Unknown, want)
	}
}

// TestReportRefusesWhatItCannotCount.
func TestReportRefusesWhatItCannotCount(t *testing.T) {
	for _, report := range []string{``, `{"results":[]}`, `null`, `[] []`, `[{"messages":[]}]`, `[{"filePath":"/p/a.js"}]`,
		`[{"filePath":"/q/a.js","messages":[]}]`, `[{"filePath":"../a.js","messages":[]}]`} {
		if _, err := (Eslint{}).Report(wire.ReportRequest{Root: "/p", Report: wire.File{Data: wire.Bytes{Data: []byte(report)}}}); err == nil {
			t.Errorf("%q was counted", report)
		}
	}
}
