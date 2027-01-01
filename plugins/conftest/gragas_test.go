package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestNoStepPlacesOverAFile plays the plan as gragas does: reads and runs share one folder, which holds the project's
// files, and a step places a file only where none is. Risk: the run step is refused, and the run has no findings.
func TestNoStepPlacesOverAFile(t *testing.T) {
	t.Parallel()
	const rego = "policy/deny.rego"
	folder := map[string]string{rego: "package main\n\ndeny contains \"no\" if input.bad\n"}
	have := []wire.Result{}
	for round := 0; ; round++ {
		got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Scratch: "/scratch", Config: []wire.Config{}, Have: have},
			For: wire.ForRun, Target: "config", Round: round, Fixtures: []string{"a.yaml"}})
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		for _, s := range got.Steps {
			switch {
			case s.Read != nil:
				// The one policy file, which the default policy folder's glob matches.
				have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: rego, Data: wire.Bytes{Data: []byte(folder[rego])}}}})
			case s.Run != nil:
				for _, f := range s.Run.Place {
					if _, there := folder[f.Path]; there {
						t.Errorf("round %d: %v places %s, where a file is", round, s.Run.Argv, f.Path)
					}
					folder[f.Path] = string(f.Data.Data)
				}
			}
		}
		if got.Final {
			return
		}
	}
}
