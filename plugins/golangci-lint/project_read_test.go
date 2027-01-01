package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// TestABuildReadsTheConfigOnceAfterTheProjectsFileIsLaidOver holds the reads of a large config, not its time: the
// project's file as written, and the two laid over each other. No step after that reads it.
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
	if large != 2 {
		t.Errorf("a large config was read %d times, want 2", large)
	}
}

// TestAFileReadAsJSONIsTheNodeItsJSONReadsAs holds what stands in for a second read: every kind of scalar.
func TestAFileReadAsJSONIsTheNodeItsJSONReadsAs(t *testing.T) {
	in := []byte("# c\na: [1, 0x10, -3, 1.0, 2.5, 1e30, .5, yes, True, ~, null, '', 'a <b> &', \"q\\\"\\t\", 2026-12-28, 18446744073709551615]\nb: {c: 010, d: !!str 5}\n")
	if _, err := document(in); err != nil {
		in = []byte(strings.Replace(string(in), ", d: !!str 5", "", 1))
	}
	got, text, err := readJSON(in)
	if err != nil {
		t.Fatal(err)
	}
	want, err := document(text)
	if err != nil {
		t.Fatal(err)
	}
	var walk func(g, w *yaml.Node)
	walk = func(g, w *yaml.Node) {
		if g.Kind != w.Kind || g.Tag != w.Tag || g.Value != w.Value || len(g.Content) != len(w.Content) {
			t.Fatalf("%q %s, want %q %s", g.Value, g.Tag, w.Value, w.Tag)
		}
		for i := range g.Content {
			walk(g.Content[i], w.Content[i])
		}
	}
	walk(got, want)
}

// longProject is a long file of the project's own: many depguard rows, and after them one line that switches a linter of
// the rulebook's off, on the line it answers with.
func longProject() (text []byte, off int) {
	var own strings.Builder
	own.WriteString("linters:\n  settings:\n    depguard:\n      rules:\n        widgets:\n          deny:\n")
	for i := 0; own.Len() < 360<<10; i++ {
		fmt.Fprintf(&own, "            - pkg: example.test/widget/part%05d\n              desc: a made-up part, take the sprocket instead, é\n", i)
	}
	own.WriteString("  disable:\n    - errcheck\n")
	return []byte(own.String()), strings.Count(own.String(), "\n")
}

// compareLongProject builds with the long file and asks compare about it. large counts the texts over half its size that
// the YAML library reads in compare alone.
func compareLongProject(t *testing.T) (got wire.CompareResponse, off, large int) {
	t.Helper()
	own, off := longProject()
	packages := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
		PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
		Files:       []string{}, Exempt: []string{},
	}}}}
	files := []wire.File{file(mergeFile, own)}
	p := newTest(t)
	built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Inputs: noSettings(), Own: files, Packages: packages})
	if err != nil {
		t.Fatal(err)
	}
	was := onYAML
	onYAML = func(n int) {
		if n > len(own)/2 {
			large++
		}
	}
	t.Cleanup(func() { onYAML = was })
	got, err = p.Compare(wire.CompareRequest{Packages: packages, Own: files,
		Built: []wire.File{file(asGragasGives, []byte(built.Files[0].Text))}})
	if err != nil {
		t.Fatal(err)
	}
	return got, off, large
}

// TestACompareHasTheYAMLLibraryReadOnlyTheProjectsFile holds the reads of a long config, not its time: the built file is
// JSON and is read as JSON, and the project's file is read once.
func TestACompareHasTheYAMLLibraryReadOnlyTheProjectsFile(t *testing.T) {
	if _, _, large := compareLongProject(t); large != 1 {
		t.Errorf("the YAML library read a long text %d times, want 1", large)
	}
}

// TestACompareAnswersTheLinesOfALongFile: what compare lays over the entries it takes from the file it has read, and the
// lines it answers with are still the file's.
func TestACompareAnswersTheLinesOfALongFile(t *testing.T) {
	got, off, _ := compareLongProject(t)
	var weaker, first []int
	for _, l := range got.Lines {
		switch {
		case l.Verdict == wire.VerdictWeaker:
			weaker = append(weaker, l.Line)
		case len(first) == 0:
			first = append(first, l.Line)
		}
	}
	if !slices.Equal(weaker, []int{off}) || !slices.Equal(first, []int{7}) {
		t.Errorf("weaker on lines %v and the first other line on %v, want %d and 7", weaker, first, off)
	}
}
