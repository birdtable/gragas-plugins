package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// recorded is the output of a lint of the pinned spectral, which the recording placed in /scratch.
func recorded(t *testing.T, call string) []byte {
	t.Helper()
	data, err := os.ReadFile("4.0.0/testdata/recordings/6.17.1/" + call + "-0-1.stdout")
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
	return p.Report(wire.ReportRequest{ToolVersion: "6.17.1", Root: "/scratch", Packages: packages, Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: report}}})
}

// TestAReportIsCounted: a result counts by the rule of its code and by its file, and a code with no entry is unknown.
func TestAReportIsCounted(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "paths-kebab-case", Rules: []string{"api.paths"}}}}}}
	got, err := reportOf(recorded(t, "29-findings"), packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "api.paths", Path: "planted.yaml", Count: 1}}
	if !reflect.DeepEqual(got.Counts, want) {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	unheld, err := reportOf(recorded(t, "29-findings"), nil)
	if err != nil || len(unheld.Counts) != 0 || !reflect.DeepEqual(unheld.Unknown, []string{"paths-kebab-case"}) {
		t.Errorf("with no entry: %+v, %v", unheld, err)
	}
	clean, err := reportOf(recorded(t, "30-findings"), packages)
	if err != nil || len(clean.Counts) != 0 || len(clean.Unknown) != 0 {
		t.Errorf("a clean report: %+v, %v", clean, err)
	}
}

// TestAReportThatIsNoRunIsNeverZero: nothing, a cut report, another form and a file outside the project are errors.
func TestAReportThatIsNoRunIsNeverZero(t *testing.T) {
	whole := recorded(t, "29-findings")
	for name, report := range map[string]string{
		"empty":      "",
		"cut":        string(whole[:len(whole)/2]),
		"two":        `[][]`,
		"null":       `null`,
		"other form": `{"results":[]}`,
		"no code":    `[{"source":"/scratch/a.yaml"}]`,
		"no source":  `[{"code":"x"}]`,
		"outside":    `[{"code":"x","source":"/elsewhere/a.yaml"}]`,
	} {
		if got, err := reportOf([]byte(report), nil); err == nil {
			t.Errorf("%s: counted as %+v", name, got)
		}
	}
}
