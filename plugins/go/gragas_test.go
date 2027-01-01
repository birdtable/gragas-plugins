package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestNoStepPlacesOverAFile plays the plan as gragas does: reads and runs share one folder, which holds the project's
// files, and a step places a file only where none is. Risk: a step is refused, and the run has no findings.
func TestNoStepPlacesOverAFile(t *testing.T) {
	t.Parallel()
	folder := map[string]string{
		"tools/go.mod": mod,
		"tools/go.sum": "example.test/analyzers v1.2.3 h1:abc=\n",
		placedAt:       `{"on": ["vetlint"], "flags": {}}`,
	}
	have := []wire.Result{}
	for round := 0; ; round++ {
		got, err := GoVet{}.Plan(plan(round, have...))
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		for _, s := range got.Steps {
			switch {
			case s.Read != nil:
				have = append(have, read(file(s.Read.Glob, folder[s.Read.Glob])))
			case s.Run != nil:
				for _, f := range s.Run.Place {
					if _, there := folder[f.Path]; there {
						t.Errorf("round %d: %v places %s, where a file is", round, s.Run.Argv, f.Path)
					}
					folder[f.Path] = string(f.Data.Data)
				}
				r := ran(0, "/cache/vetlint\n", "")
				r.Round = round
				have = append(have, r)
			}
		}
		if got.Final {
			return
		}
	}
}
