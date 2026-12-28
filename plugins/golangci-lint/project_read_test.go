package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestABuildReadsTheConfigOnceAfterTheProjectsFileIsLaidOver holds the reads of a large config, not its time: the
// project's file as written, the same file as JSON, and the two laid over each other. No step after that reads it.
func TestABuildReadsTheConfigOnceAfterTheProjectsFileIsLaidOver(t *testing.T) {
	var own strings.Builder
	own.WriteString("linters:\n  settings:\n    depguard:\n      rules:\n        widgets:\n          deny:\n")
	for i := 0; own.Len() < 360<<10; i++ {
		fmt.Fprintf(&own, "            - pkg: example.test/widget/part%05d\n              desc: a made-up part, take the sprocket instead\n", i)
	}
	large := 0
	was := onRead
	onRead = func(n int) {
		if n > own.Len()/2 {
			large++
		}
	}
	t.Cleanup(func() { onRead = was })

	r, err := newTest(t).Build(wire.BuildRequest{ToolVersion: "2.15.0", Inputs: noSettings(),
		Own: []wire.File{file(mergeFile, []byte(own.String()))},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
			PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			Files:       []string{}, Exempt: []string{},
		}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Files) == 0 || len(r.Files[0].Text) < own.Len()/2 {
		t.Fatalf("the project's rows are not in the built file")
	}
	if large != 3 {
		t.Errorf("a large config was read %d times, want 3", large)
	}
}
