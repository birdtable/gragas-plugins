package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// recorded is the output of a run of the pinned knip.
func recorded(t *testing.T, call string) []byte {
	t.Helper()
	data, err := os.ReadFile("4.0.0/testdata/recordings/6.56.0/" + call + "/0-0.stdout")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func reportOf(report []byte, root string, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	p, err := New()
	if err != nil {
		return wire.ReportResponse{}, err
	}
	return p.Report(wire.ReportRequest{ToolVersion: "6.56.0", Root: root, Packages: packages, Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: report}}})
}

// TestAReportIsCounted: an issue counts by the rule of its type and by its file, and a type with no entry is unknown.
func TestAReportIsCounted(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{Key: "files", Rules: []string{"dead.files"}}}}}
	got, err := reportOf(recorded(t, "call-2-findings"), "/p", packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "dead.files", Path: "src/orphan.ts", Count: 1}}
	if !reflect.DeepEqual(got.Counts, want) {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	unheld, err := reportOf(recorded(t, "call-2-findings"), "/p", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(unheld.Counts) != 0 || len(unheld.Unknown) == 0 {
		t.Errorf("with no entry: counts %+v, unknown %v", unheld.Counts, unheld.Unknown)
	}
	clean, err := reportOf(recorded(t, "call-3-findings"), "/p", packages)
	if err != nil || len(clean.Counts) != 0 || len(clean.Unknown) != 0 {
		t.Errorf("a clean report: %+v, %v", clean, err)
	}
}

// TestAReportThatIsNoRunIsNeverZero: nothing, a cut report, another form, hidden issues and a file outside the
// project are errors.
func TestAReportThatIsNoRunIsNeverZero(t *testing.T) {
	whole := recorded(t, "call-2-findings")
	for name, report := range map[string]string{
		"empty":      "",
		"cut":        string(whole[:len(whole)/2]),
		"two":        `{"issues":[]}{"issues":[]}`,
		"other form": `[]`,
		"no issues":  `{"files":[]}`,
		"unknown":    `{"issues":[{"file":"a.ts","later":[{"name":"x"}]}]}`,
		"hidden":     `{"issues":[],"suppressed":[{}]}`,
		"outside":    `{"issues":[{"file":"../a.ts","files":[{"name":"a.ts"}]}]}`,
	} {
		if got, err := reportOf([]byte(report), "/p", nil); err == nil {
			t.Errorf("%s: counted as %+v", name, got)
		}
	}
}
