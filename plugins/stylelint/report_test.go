package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func reportOf(t *testing.T, root, report string, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	t.Helper()
	return Stylelint{}.Report(wire.ReportRequest{Root: root, Packages: packages, Report: wire.File{Data: wire.Bytes{Data: []byte(report)}}})
}

// TestReportCountsWhatStylelintSaved: the reports Stylelint wrote at the two ends of the range count by rule and file,
// in the deepest package alone. A file that did not parse is no rule's, and a rule the version lacks is never counted.
func TestReportCountsWhatStylelintSaved(t *testing.T) {
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Rules: []string{rule}}}
	}
	packages := []wire.BuildPackage{
		{Entries: []wire.BuildEntry{entry("color-no-hex", "root-hex"), entry("value-no-invalid", "value")}},
		{Folder: "web", Entries: []wire.BuildEntry{entry("color-no-hex", "web-hex")}},
	}
	for version, unknown := range map[string][]string{
		"17.16.0": {"at-charset-rule-no-invalid", "block-no-empty", "value-no-invalid"},
		"18.2.0":  {"block-no-empty"},
	} {
		saved, err := os.ReadFile(filepath.Join(bundle, "testdata", "reports", version+".json"))
		if err != nil {
			t.Fatal(err)
		}
		got, err := reportOf(t, "/project", string(saved), packages)
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, c := range got.Counts {
			said = append(said, fmt.Sprintf("%s %s %d", c.Path, c.Rule, c.Count))
		}
		want := []string{"a.css root-hex 1", "web/src/b.css web-hex 1"}
		if !slices.Equal(said, want) || !slices.Equal(got.Unknown, unknown) {
			t.Errorf("%s: counts %q, unknown %q; want %q and %q", version, said, got.Unknown, want, unknown)
		}
		if _, err := reportOf(t, "/project", strings.TrimSpace(string(saved))[:len(saved)/2], packages); err == nil {
			t.Errorf("%s: a report cut off was counted", version)
		}
	}
}

// TestReportCountsAPartOfARule: a warning of a shared rule counts under the part whose property it names, and a rule
// that is off or outside the file counts nothing.
func TestReportCountsAPartOfARule(t *testing.T) {
	entry := func(key, rule string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Rules: []string{rule}}, Files: files}
	}
	off := entry("color-no-hex", "off")
	off.Off = true
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{
		off, entry("color-no-hex", "elsewhere", "other/**"), entry("declaration-property-value-allowed-list:stacking", "stacking"),
	}}}
	got, err := reportOf(t, "", `[{"source":"a.css","warnings":[{"rule":"color-no-hex"},
	 {"rule":"declaration-property-value-allowed-list","text":"Not allowed \"z-index: 5\" [r.1/stacking: z-index] (declaration-property-value-allowed-list)"}]}]`, packages)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Counts) != 1 || got.Counts[0].Rule != "stacking" || len(got.Unknown) != 0 {
		t.Errorf("counts %+v, unknown %q", got.Counts, got.Unknown)
	}
}

// TestReportRefusesWhatItCannotCount.
func TestReportRefusesWhatItCannotCount(t *testing.T) {
	for _, report := range []string{``, `[]`, `{"results":[]}`, `null`, `[{"source":"/p/a.css","warnings":[]}] []`,
		`[{"warnings":[]}]`, `[{"source":"/p/a.css"}]`, `[{"source":"/q/a.css","warnings":[]}]`, `[{"source":"../a.css","warnings":[]}]`,
		`[{"source":"/p/a.css","invalidOptionWarnings":[{"text":"x"}],"warnings":[]}]`} {
		if _, err := reportOf(t, "/p", report, nil); err == nil {
			t.Errorf("%q was counted", report)
		}
	}
}
