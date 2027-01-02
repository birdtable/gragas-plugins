package main

import (
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// block is the end of a run with --extendedDiagnostics, cut to the lines the plugin reads.
const block = "Files:          71\nCheck time:  0.40s\nTotal time:  0.62s\n"

const faulty = "src/a.ts(1,14): error TS2322: no.\n  Type 'x' is not assignable.\nsrc/a.ts(2,1): error TS6133: unused.\n" +
	".sst/platform/c.ts(1,1): error TS7006: theirs.\nnode_modules/d/e.d.ts(1,1): error TS2304: theirs.\n" + block

func countedOf(report string, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	p, err := New()
	if err != nil {
		return wire.ReportResponse{}, err
	}
	return p.Report(wire.ReportRequest{ToolVersion: "6.0.3", Root: "/p", Packages: packages, Report: wire.File{Path: "tsc.txt", Data: wire.Bytes{Data: []byte(report)}}})
}

// TestEveryDiagnosticCountsUnderStrict: by rule and file, under each rule of strict, without .sst and node_modules.
func TestEveryDiagnosticCountsUnderStrict(t *testing.T) {
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{reportEntry("strict", true, "ts.compiler.1", "ts.compiler.3")}}}
	got, err := countedOf(faulty, packages)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.RuleCount{{Rule: "ts.compiler.1", Path: "src/a.ts", Count: 2}, {Rule: "ts.compiler.3", Path: "src/a.ts", Count: 2}}
	if !reflect.DeepEqual(got.Counts, want) || len(got.Unknown) != 0 {
		t.Errorf("counts %+v, unknown %v", got.Counts, got.Unknown)
	}
	unheld, err := countedOf(faulty, nil)
	if err != nil || len(unheld.Counts) != 0 || !reflect.DeepEqual(unheld.Unknown, []string{"strict"}) {
		t.Errorf("with no entry: %+v, %v", unheld, err)
	}
	clean, err := countedOf(block, packages)
	if err != nil || len(clean.Counts) != 0 || len(clean.Unknown) != 0 {
		t.Errorf("a clean report: %+v, %v", clean, err)
	}
}

// TestTheRecordedCleanRunCountsNothing: testdata/report/clean.txt is all that TypeScript 6.0.3 printed with
// --noEmit --pretty false --extendedDiagnostics over one file without a fault.
func TestTheRecordedCleanRunCountsNothing(t *testing.T) {
	report, err := os.ReadFile("testdata/report/clean.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := countedOf(string(report), []wire.BuildPackage{{Entries: []wire.BuildEntry{reportEntry("strict", true, "ts.compiler.1")}}})
	if err != nil || len(got.Counts) != 0 || len(got.Unknown) != 0 {
		t.Errorf("%+v, %v", got, err)
	}
}

// TestATscReportThatIsNoRunIsNeverZero: no closing block, a cut report, no file read, colour, a fault of the config
// a run that checked no types and a file outside the project are errors.
func TestATscReportThatIsNoRunIsNeverZero(t *testing.T) {
	for name, report := range map[string]string{
		"empty":     "",
		"no block":  "src/a.ts(1,1): error TS2322: no.\n",
		"cut":       faulty[:len(faulty)-3],
		"two runs":  block + block,
		"more":      block + "src/a.ts(1,1): error TS2322: no.\n",
		"no file":   "Files: 0\nTotal time: 0.01s\n",
		"colour":    "src/a.ts:1:1 - \x1b[91merror\x1b[0m TS2322: no.\n" + block,
		"pretty":    "src/a.ts:1:1 - error TS2322: no.\n" + block,
		"no place":  "error TS18003: No inputs were found.\n" + block,
		"no check":  "src/a.ts(1,1): error TS1005: ';' expected.\nFiles:          71\nTotal time:  0.62s\n",
		"composite": "src/a.ts(1,1): error TS6379: composite.\n" + block,
		"config":    "tsconfig.json(3,5): error TS5023: Unknown compiler option.\n" + block,
		"outside":   "../a.ts(1,1): error TS2322: no.\n" + block,
	} {
		if got, err := countedOf(report, nil); err == nil {
			t.Errorf("%s: counted as %+v", name, got)
		}
	}
}
