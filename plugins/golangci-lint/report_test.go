package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func boundEntry(key, rule string, off bool, files, exempt []string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Off: off, Rules: []string{rule}}, Files: files, Exempt: exempt}
}

func reportOf(t *testing.T, report, root string, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	t.Helper()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	return p.Report(wire.ReportRequest{ToolVersion: "2.15.0", Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: []byte(report)}}, Root: root, Packages: packages})
}

// TestReportCountsByRuleAndFile counts a report: two issues of a linter in one file, paths written from the root and
// absolute below it, the deepest package's entries alone, their files and exempt globs, an entry switched off, and a
// linter no entry names.
func TestReportCountsByRuleAndFile(t *testing.T) {
	issue := func(linter, file string) string {
		return fmt.Sprintf(`{"FromLinter":%q,"Pos":{"Filename":%q,"Line":1}}`, linter, file)
	}
	report := `{"Issues":[` + strings.Join([]string{
		issue("errcheck", "a.go"), issue("errcheck", "/w/p/a.go"), issue("errcheck", `sub\b.go`),
		issue("errcheck", "sub/gen.go"), issue("lll", "a.go"), issue("lll", "cmd/c.go"),
		issue("dupl", "a.go"), issue("nosuch", "a.go"),
	}, ",") + `],"Report":{}}`
	got, err := reportOf(t, report, "/w/p/", []wire.BuildPackage{
		{Folder: "", Entries: []wire.BuildEntry{
			boundEntry("errcheck", "errors.checked", false, nil, nil),
			boundEntry("lll", "lines.short", false, []string{"cmd/**"}, nil),
			boundEntry("dupl", "no.copies", true, nil, nil),
		}},
		{Folder: "sub", Entries: []wire.BuildEntry{boundEntry("errcheck", "errors.in-sub", false, nil, []string{"**/gen.go"})}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var counts []string
	for _, c := range got.Counts {
		counts = append(counts, fmt.Sprintf("%s %s %d", c.Rule, c.Path, c.Count))
	}
	slices.Sort(counts)
	if want := []string{"errors.checked a.go 2", "errors.in-sub sub/b.go 1", "lines.short cmd/c.go 1"}; !slices.Equal(counts, want) {
		t.Errorf("counts %q, want %q", counts, want)
	}
	if !slices.Equal(got.Unknown, []string{"nosuch"}) {
		t.Errorf("unknown %q, want nosuch alone", got.Unknown)
	}
}

// TestReportRefusesWhatIsNoReport holds each refusal of a report that cannot be counted.
func TestReportRefusesWhatIsNoReport(t *testing.T) {
	for name, report := range map[string]string{
		"empty":            "",
		"text after":       `{"Issues":[]} 1 issues:`,
		"no Issues":        `{"runs":[]}`,
		"not a list":       `{"Issues":{}}`,
		"an issue unnamed": `{"Issues":[{"Pos":{"Filename":"a.go"}}]}`,
		"above the root":   `{"Issues":[{"FromLinter":"errcheck","Pos":{"Filename":"../a.go"}}]}`,
		"another root":     `{"Issues":[{"FromLinter":"errcheck","Pos":{"Filename":"/else/a.go"}}]}`,
	} {
		if got, err := reportOf(t, report, "/w/p", nil); err == nil {
			t.Errorf("%s: answered %+v", name, got)
		}
	}
	if got, err := reportOf(t, `{"Issues":null}`, "/w/p", nil); err != nil || len(got.Counts) != 0 {
		t.Errorf("a report of no issues: %+v, %v", got, err)
	}
}
