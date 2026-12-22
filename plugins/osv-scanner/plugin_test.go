package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestGoSettingsAreInTheValue: both settings change which standard library advisories a go.mod matches, so the
// entry's value shows them.
func TestGoSettingsAreInTheValue(t *testing.T) {
	text := "GoVersionOverride = \"9.9.9\"\nScanGoModVersion = true\n"
	res, err := OSV{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(configName, text)}, ran(0, "{\"results\": []}\n", "", false)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"goVersionOverride":"9.9.9"`, `"scanGoModVersion":true`} {
		if got := string(res.Entries[0].Value); !strings.Contains(got, want) {
			t.Errorf("the value %s has no %s", got, want)
		}
	}
}

// TestAReportBesideAnErrorIsNotAScan: osv-scanner exits 1 with a report when one ecosystem's database did not load
// and another's found advisories, and the report says nothing of the ecosystem it left out.
func TestAReportBesideAnErrorIsNotAScan(t *testing.T) {
	stderr := "could not load db for npm ecosystem: unable to fetch OSV database: no offline version of the OSV database is available\n"
	res, err := OSV{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(1, planted, stderr, false)), Fixtures: []string{"src/go.mod", db}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Ran || !strings.Contains(res.Why, "npm") {
		t.Errorf("ran %v, why %q: want not run, naming the ecosystem", res.Ran, res.Why)
	}
}
