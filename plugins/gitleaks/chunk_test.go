package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestSecondRoundFitsTheContract: the files with leaks are collected 16 to a run and no more than 16 runs.
func TestSecondRoundFitsTheContract(t *testing.T) {
	for files, steps := range map[int]int{1: 1, 16: 1, 17: 2, 256: 16, 400: 16} {
		var fixtures, found []string
		for i := range files {
			f := fmt.Sprintf("src/%03d.txt", i)
			fixtures = append(fixtures, f)
			found = append(found, strings.Trim(leaks(f, 1), "[]\n"))
		}
		resp, err := Gitleaks{}.Plan(wire.PlanRequest{Gathered: gathered(nil, ran(0, "["+strings.Join(found, ",")+"]", "", false)), For: wire.ForRun, Target: "source", Round: 1, Fixtures: fixtures})
		if err != nil || !resp.Final || len(resp.Steps) != steps {
			t.Fatalf("%d files: %d steps, final %v, %v; want %d", files, len(resp.Steps), resp.Final, err, steps)
		}
		for _, s := range resp.Steps {
			if len(s.Run.Collect) > perRun {
				t.Errorf("%d files: a run collects %d", files, len(s.Run.Collect))
			}
		}
	}
}
