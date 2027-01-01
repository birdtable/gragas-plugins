package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// cruised is the report of a cruise of the pinned dependency-cruiser.
func cruised(t *testing.T, call string) []byte {
	t.Helper()
	data, err := os.ReadFile("5.0.0/testdata/recordings/18.9.0/" + call + "-findings/0-1.stdout")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func reportOf(report []byte, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	p, err := New()
	if err != nil {
		return wire.ReportResponse{}, err
	}
	return p.Report(wire.ReportRequest{ToolVersion: "18.9.0", Root: "/p", Packages: packages, Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: report}}})
}

// TestAReportIsCounted: a violation counts by its rule and by the module it is from, and a rule with no entry is
// unknown.
func TestAReportIsCounted(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "no-circular", Rules: []string{"arch.cycles"}}}}}}
	got, err := reportOf(cruised(t, "call-1"), packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "arch.cycles", Path: "bad/a.js", Count: 1}}
	if !reflect.DeepEqual(got.Counts, want) || !reflect.DeepEqual(got.Unknown, []string{"not-to-unresolvable"}) {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	clean, err := reportOf(cruised(t, "call-2"), packages)
	if err != nil || len(clean.Counts) != 0 || len(clean.Unknown) != 0 {
		t.Errorf("a clean report: %+v, %v", clean, err)
	}
}

// TestAReportThatIsNoRunIsNeverZero: nothing, a cut report, another form, a cruise of no module and a file outside
// the project are errors.
func TestAReportThatIsNoRunIsNeverZero(t *testing.T) {
	whole := cruised(t, "call-1")
	for name, report := range map[string]string{
		"empty":         "",
		"cut":           string(whole[:len(whole)/2]),
		"two":           `{}{}`,
		"other form":    `[]`,
		"no violations": `{"summary":{"totalCruised":1}}`,
		"no module":     `{"summary":{"totalCruised":0,"violations":[]}}`,
		"no rule":       `{"summary":{"totalCruised":1,"violations":[{"from":"a.js"}]}}`,
		"outside":       `{"summary":{"totalCruised":1,"violations":[{"from":"../a.js","rule":{"name":"x"}}]}}`,
	} {
		if got, err := reportOf([]byte(report), nil); err == nil {
			t.Errorf("%s: counted as %+v", name, got)
		}
	}
}
