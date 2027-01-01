package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// deadLinks is written by hand in the form the plugin reads: no run of the pinned lychee with a dead link is
// recorded yet.
const deadLinks = `{"total":3,"errors":2,"timeouts":1,"error_map":{"./docs/a.md":[{"url":"file:///p/x"},{"url":"file:///p/y"}]},"timeout_map":{"./docs/a.md":[{"url":"https://example.com"}]}}`

func reportOf(report []byte, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	p, err := New()
	if err != nil {
		return wire.ReportResponse{}, err
	}
	return p.Report(wire.ReportRequest{ToolVersion: "0.24.2", Root: "/p", Packages: packages, Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: report}}})
}

// TestAReportIsCounted: the dead and timed out links of a file are one count, and with no entry the key is unknown.
func TestAReportIsCounted(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "offline", Rules: []string{"docs.links"}}}}}}
	got, err := reportOf([]byte(deadLinks), packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "docs.links", Path: "docs/a.md", Count: 3}}
	if !reflect.DeepEqual(got.Counts, want) {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	unheld, err := reportOf([]byte(deadLinks), nil)
	if err != nil || len(unheld.Counts) != 0 || !reflect.DeepEqual(unheld.Unknown, []string{"offline"}) {
		t.Errorf("with no entry: %+v, %v", unheld, err)
	}
}

// TestAReportThatIsNoRunIsNeverZero: nothing, a run over no file, a cut report, another form, a failure with no link and an input that is
// no file of the project are errors.
func TestAReportThatIsNoRunIsNeverZero(t *testing.T) {
	// The recorded run over no file: a glob that matches nothing.
	noFile, err := os.ReadFile("5.0.0/testdata/recordings/0.24.2/0-0.stdout")
	if err != nil {
		t.Fatal(err)
	}
	for name, report := range map[string]string{
		"no file":      string(noFile),
		"no error map": `{"total":2,"errors":1,"timeouts":1,"error_map":{},"timeout_map":{"./a.md":[{}]}}`,
		"empty":        "",
		"cut":          deadLinks[:len(deadLinks)/2],
		"two":          `{}{}`,
		"other form":   `[]`,
		"no maps":      `{"total":0,"errors":0}`,
		"no link":      `{"total":1,"errors":1,"error_map":{},"timeout_map":{}}`,
		"outside":      `{"total":1,"errors":1,"error_map":{"../a.md":[{}]},"timeout_map":{}}`,
		"a page":       `{"total":1,"errors":1,"error_map":{"https://example.com":[{}]},"timeout_map":{}}`,
	} {
		if got, err := reportOf([]byte(report), nil); err == nil {
			t.Errorf("%s: counted as %+v", name, got)
		}
	}
}
