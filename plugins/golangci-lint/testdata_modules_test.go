package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func namedArgs(t *testing.T, files []string) []string {
	t.Helper()
	p, err := newTest(t).Plan(runRequest(files, 0))
	if err != nil || !p.Final {
		t.Fatalf("%v: %+v %v", files, p, err)
	}
	var out []string
	for _, s := range p.Steps {
		if s.Run != nil {
			out = append(out, s.Run.Argv[len(s.Run.Argv)-1])
		}
	}
	return out
}

// A module under testdata is left out, in the run and in the build lines read, and the rest is linted: the root go.mod,
// with no .go file beside it, is read from their package.
func TestAModuleUnderTestdataIsLeftOut(t *testing.T) {
	files := []string{"go.mod", "internal/l/l.go", "testdata/fx/fx.go", "testdata/fx/go.mod", "a/testdata/go.mod", "a/testdata/deep/d.go"}
	if got := namedArgs(t, files); !slices.Equal(got, []string{"{scratch}/internal/l/l.go"}) {
		t.Fatal(got)
	}
	// The left out file has a build line that would stop the answer, and it is held to none.
	read := wire.Result{Kind: wire.KindRead, Files: []wire.File{
		{Path: "internal/l/l.go", Data: wire.Bytes{Data: []byte("package l\n")}},
		{Path: "testdata/fx/fx.go", Data: wire.Bytes{Data: []byte("//go:build never\n\npackage fx\n")}},
	}}
	r, err := newTest(t).Findings(wire.FindingsRequest{Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Have: []wire.Result{read, ran(1, 1, "", [2]string{"depguard", "internal/l/l.go"})}}, Fixtures: files})
	if err != nil || !r.Ran || len(r.Findings) != 1 || r.Findings[0].Path != "internal/l/l.go" {
		t.Fatalf("%+v %v", r, err)
	}
}

// Any other module below the root keeps its run from the root, which the tool fails: one the root replaces a module
// with, one in a folder whose name only holds the word, and testdata files with no go.mod of their own under testdata.
func TestAnotherModuleIsLintedAsBefore(t *testing.T) {
	for _, c := range []struct {
		files []string
		want  []string
	}{
		{[]string{"a.go", "go.mod", "libs/x/go.mod", "libs/x/x.go"}, []string{"{scratch}/a.go", "{scratch}/libs/x"}},
		{[]string{"mytestdata/go.mod", "mytestdata/x.go"}, []string{"{scratch}/mytestdata"}},
		{[]string{"libs/x/go.mod", "libs/x/testdata/x.go"}, []string{"{scratch}/libs/x", "{scratch}/libs/x/testdata/x.go"}},
	} {
		if got := namedArgs(t, c.files); !slices.Equal(got, c.want) {
			t.Fatalf("%v: %v", c.files, got)
		}
	}
}

// A .go file of another module is none of the root's, so the root go.mod beside it alone is named with nothing that
// reads it.
func TestAnotherModulesFileDoesNotReadTheRootGoMod(t *testing.T) {
	files := []string{"go.mod", "libs/x/go.mod", "libs/x/x.go"}
	if got := namedArgs(t, files); len(got) != 0 {
		t.Fatal(got)
	}
	if r := findingsOf(t, files); r.Ran || !strings.HasPrefix(r.Why, "go.mod: ") {
		t.Fatalf("%+v", r)
	}
}

// With every named file left out there is no run, and never a clean answer: an empty list of files would lint the whole
// project.
func TestEveryFileLeftOutDidNotRun(t *testing.T) {
	files := []string{"testdata/fx/go.mod", "testdata/fx/fx.go"}
	if got := namedArgs(t, files); len(got) != 0 {
		t.Fatal(got)
	}
	if r := findingsOf(t, files); r.Ran || !strings.Contains(r.Why, "testdata") {
		t.Fatalf("%+v", r)
	}
}
