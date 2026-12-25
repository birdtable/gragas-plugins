package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestExitWithNothingReadDidNotRun: a code other than 0 with a whole report that holds nothing is not a clean run.
// The same report at exit 0 is one.
func TestExitWithNothingReadDidNotRun(t *testing.T) {
	for _, exit := range []int{1, 0} {
		cut := false
		run := wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte("Linting: 1 file\nSummary: 0 issues in 0 files\n")},
			Stderr: &wire.Bytes{Data: []byte("boom\nmore\n")}, Cut: &cut, Files: []wire.File{{Path: reportName, Data: wire.Bytes{Data: []byte("[]")}}}}
		res, err := Markdownlint{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/s", Config: []wire.Config{}, Have: []wire.Result{run}}, Fixtures: []string{"a"}})
		if err != nil {
			t.Fatal(err)
		}
		if exit != 0 && (res.Ran || !strings.Contains(res.Why, "exited 1") || !strings.Contains(res.Why, "boom")) {
			t.Errorf("exit %d: ran %v (%s), want not run, with the code and the first line of stderr", exit, res.Ran, res.Why)
		}
		if exit == 0 && !res.Ran {
			t.Errorf("exit 0: not run (%s), want a clean run", res.Why)
		}
	}
}
