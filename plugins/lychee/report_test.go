package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// deadLink and cleanLink are what lychee 0.24.2 printed with --offline --format json over a file with a link to a
// file that is not there, and over one with a link that holds. White space and the durations are left out, and
// the folder is written anew.
const (
	deadLink = `{"total":1,"unique":1,"successful":0,"unknown":0,"unsupported":0,"timeouts":0,"redirects":0,"remaps":0,
"excludes":0,"errors":1,"cached":0,"success_map":{},"error_map":{"docs/broken.md":[
{"url":"file:///home/user/site/docs/missing.md",
"status":{"text":"File not found. Check if file exists and path is correct",
"details":"File not found. Check if file exists and path is correct"},"span":{"line":3,"column":3}}]},
"timeout_map":{},"suggestion_map":{},"redirect_map":{},"excluded_map":{},"detailed_stats":false}`
	cleanLink = `{"total":1,"unique":1,"successful":1,"unknown":0,"unsupported":0,"timeouts":0,"redirects":0,"remaps":0,
"excludes":0,"errors":0,"cached":0,"success_map":{},"error_map":{},"timeout_map":{},"suggestion_map":{},
"redirect_map":{},"excluded_map":{},"detailed_stats":false}`
)

// deadAndSlow is written by hand: a run offline has no link that times out.
const deadAndSlow = `{"total":3,"errors":2,"timeouts":1,"error_map":{"./docs/a.md":[{"url":"file:///p/x"},{"url":"file:///p/y"}]},"timeout_map":{"./docs/a.md":[{"url":"https://example.com"}]}}`

func reportOf(report []byte, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	p, err := New()
	if err != nil {
		return wire.ReportResponse{}, err
	}
	return p.Report(wire.ReportRequest{ToolVersion: "0.24.2", Root: "/p", Packages: packages, Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: report}}})
}

// TestAReportIsCounted: the dead and timed out links of a file are one count, and with no entry the key is unknown. The
// recorded runs count their one dead link and nothing for the clean one.
func TestAReportIsCounted(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "offline", Rules: []string{"docs.links"}}}}}}
	got, err := reportOf([]byte(deadAndSlow), packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "docs.links", Path: "docs/a.md", Count: 3}}
	if !reflect.DeepEqual(got.Counts, want) {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	unheld, err := reportOf([]byte(deadAndSlow), nil)
	if err != nil || len(unheld.Counts) != 0 || !reflect.DeepEqual(unheld.Unknown, []string{"offline"}) {
		t.Errorf("with no entry: %+v, %v", unheld, err)
	}
	for report, want := range map[string][]wire.RuleCount{
		deadLink:  {{Rule: "docs.links", Path: "docs/broken.md", Count: 1}},
		cleanLink: {},
	} {
		got, err := reportOf([]byte(report), packages)
		if err != nil || !reflect.DeepEqual(got.Counts, want) || len(got.Unknown) != 0 {
			t.Errorf("recorded: %+v, %v, want %+v", got, err, want)
		}
	}
}

// TestAReportThatIsNoRunIsNeverZero: nothing, a run over no file, a cut report, another form, a failure with no link
// and an input that is no file of the project are errors.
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
		"cut":          deadAndSlow[:len(deadAndSlow)/2],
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
