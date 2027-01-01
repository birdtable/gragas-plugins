package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func ran(exit int, stdout string, cut bool) *wire.Result {
	return &wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte("fatal: bad revision\nmore")}, Cut: &cut}
}

const (
	clean   = `{"fails":[],"warnings":[],"messages":[],"markdowns":[]}`
	planted = `{"fails":[{"message":"supply.bumps.1: two are bumped","file":"package.json","line":1}],"warnings":[]}`
)

func judge(r *wire.Result) ([]wire.Finding, string) {
	return findings(r, "/scratch", []string{"supply.bumps.1"}, []string{"package.json"})
}

// TestAReportGivesItsFindings: a rule's fail is a finding, and a clean report is a run with none.
func TestAReportGivesItsFindings(t *testing.T) {
	got, why := judge(ran(1, planted, false))
	if why != "" || len(got) != 1 || got[0].Key != "supply.bumps.1" || got[0].Path != "package.json" || got[0].Severity != wire.SeverityError {
		t.Errorf("the findings are %+v, %q", got, why)
	}
	if got, why := judge(ran(0, clean, false)); why != "" || len(got) != 0 {
		t.Errorf("a clean report gives %+v, %q", got, why)
	}
}

// TestARunThatJudgedNothingIsNoCleanRun: each of these is a run that did not happen.
func TestARunThatJudgedNothingIsNoCleanRun(t *testing.T) {
	for name, r := range map[string]*wire.Result{
		"no change":                 ran(0, "No git changes detected between head and x.\n", false),
		"silence":                   ran(0, "", false),
		"another form":              ran(0, "{}", false),
		"git ended with an error":   ran(128, "", false),
		"cut":                       ran(1, planted, true),
		"a fail that exits 0":       ran(0, planted, false),
		"a clean report that fails": ran(1, clean, false),
		"a crash":                   ran(1, strings.Replace(planted, "supply.bumps.1: two are bumped", "Danger failed to run dangerfile.js", 1), false),
		"a rule that is off":        ran(1, strings.Replace(planted, "supply.bumps.1", "supply.bumps.2", 1), false),
		"no file":                   ran(1, strings.Replace(planted, `"file":"package.json",`, "", 1), false),
	} {
		if got, why := judge(r); why == "" {
			t.Errorf("%s gives %+v and no reason", name, got)
		}
	}
}
