package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnUntouchedProjectHasNoLineThatIsNotCovered: the plugin builds every entry of testdata/untouched (the rulebook's
// golangci-lint bindings, rule ids made up) with the rulebook's settings.yml, and the project sets nothing of its own.
// compare then has no line to answer, finds no rule missing from the built file and leaves nothing unread. No call
// takes more than three seconds, here in native code.
func TestAnUntouchedProjectHasNoLineThatIsNotCovered(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(bundle, "testdata", "untouched", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var build wire.BuildRequest
	if err := json.Unmarshal(read("request.json"), &build); err != nil {
		t.Fatal(err)
	}
	build.Inputs = []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: read("settings.yml")}}}
	within := func(op string, start time.Time) {
		t.Helper()
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s took %s", op, took)
		}
	}
	p := newTest(t)
	start := time.Now()
	built, err := p.Build(build)
	if err != nil {
		t.Fatal(err)
	}
	within("build", start)
	if len(built.Files) == 0 || len(built.NotDone) != 0 {
		t.Fatalf("build: %d files, not done %+v", len(built.Files), built.NotDone)
	}
	files := []wire.File{}
	for _, f := range built.Files {
		files = append(files, wire.File{Path: f.Path, Data: wire.Bytes{Data: []byte(f.Text)}})
	}
	start = time.Now()
	got, err := p.Compare(wire.CompareRequest{ToolVersion: build.ToolVersion, Packages: build.Packages, Built: files})
	if err != nil {
		t.Fatal(err)
	}
	within("compare", start)
	for _, l := range got.Lines {
		if l.Verdict != "covered" {
			t.Errorf("%q is %s: ours %s, theirs %s", l.Rule, l.Verdict, l.Ours, l.Theirs)
		}
	}
	for _, m := range got.Missing {
		t.Errorf("missing %+v", m)
	}
	for _, u := range got.Unread {
		t.Errorf("unread %+v", u)
	}
	// The same request over a file that runs nothing has rules missing, so an empty answer above says something.
	bare := []wire.File{{Path: built.Files[0].Path, Data: wire.Bytes{Data: []byte("version: \"2\"\nlinters:\n  default: none\n")}}}
	got, err = p.Compare(wire.CompareRequest{ToolVersion: build.ToolVersion, Packages: build.Packages, Built: bare})
	if err != nil || len(got.Missing) == 0 {
		t.Errorf("over a file that runs nothing: missing %d, %v", len(got.Missing), err)
	}
	if n := len(build.Packages[0].Entries); n < 35 {
		t.Errorf("the request holds %d entries", n)
	}
}
