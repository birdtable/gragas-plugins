package main

import (
	"slices"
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

// TestARunReadsSubfolders holds that a run reads lockfiles below the top folder: osv-scanner 2.7 reads only the
// folder it is given unless told to recurse, and a project's lockfiles sit in subfolders too.
func TestARunReadsSubfolders(t *testing.T) {
	resp, err := OSV{}.Plan(wire.PlanRequest{Target: "source", For: wire.ForRun,
		Fixtures: []string{"src/go.mod", "osv-db/osv-scalibr/Go/all.zip"}})
	if err != nil || len(resp.Steps) != 1 || resp.Steps[0].Run == nil {
		t.Fatalf("plan: %d steps, %v", len(resp.Steps), err)
	}
	if argv := resp.Steps[0].Run.Argv; !slices.Contains(argv, "--recursive") {
		t.Errorf("the run does not recurse: %q", argv)
	}
}

// TestANoSourceRunNamesTheSandbox holds that a scan that found no lockfile, for a project with a config, says the
// sandboxed level may be why: the config takes the run to that level, where osv-scanner 2.7 cannot open the root
// folder it walks from. A project with no config is told nothing of it.
func TestANoSourceRunNamesTheSandbox(t *testing.T) {
	const none = "No package sources found, --help for usage information.\n"
	for name, cfg := range map[string][]wire.Config{"with": {conf(configName, exempting)}, "without": nil} {
		resp, err := OSV{}.Findings(wire.FindingsRequest{Gathered: gathered(cfg, ran(128, "", none, false)), Fixtures: []string{"src/go.mod", db}})
		if err != nil || resp.Ran {
			t.Fatalf("%s: ran %v, %v", name, resp.Ran, err)
		}
		if got := strings.Contains(resp.Why, "sandboxed"); got != (cfg != nil) {
			t.Errorf("%s a config, the reason is %q", name, resp.Why)
		}
	}
}
