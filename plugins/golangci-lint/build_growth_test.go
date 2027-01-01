package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestABuildsWorkForARowOfTheProjectsFileIsBounded holds the work a build does for each row of the project's own file,
// in allocations, not seconds: the rows from half a list to the whole of it, over their number. A row is one mapping of
// two strings; an encoder or a decoder made for each string takes it far past the bound.
func TestABuildsWorkForARowOfTheProjectsFileIsBounded(t *testing.T) {
	p := newTest(t)
	cost := func(rows int) float64 {
		var own strings.Builder
		own.WriteString("linters:\n  settings:\n    depguard:\n      rules:\n        widgets:\n          deny:\n")
		for i := range rows {
			fmt.Fprintf(&own, "            - pkg: example.test/widget/part%05d\n              desc: a made-up part, take the sprocket instead\n", i)
		}
		r := wire.BuildRequest{ToolVersion: "2.15.0", Inputs: noSettings(),
			Own: []wire.File{file(mergeFile, []byte(own.String()))},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
				PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
				Files:       []string{}, Exempt: []string{},
			}}}}}
		return testing.AllocsPerRun(1, func() {
			if _, err := p.Build(r); err != nil {
				t.Fatal(err)
			}
		})
	}
	const half = 500
	if each := (cost(2*half) - cost(half)) / half; each > 80 {
		t.Errorf("a row of the project's file costs %.0f allocations", each)
	}
}
