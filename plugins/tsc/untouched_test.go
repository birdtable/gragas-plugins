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
// tsc bindings, rule ids made up), and the project's tsconfig.json only extends the built file, so compare has no line
// to answer and leaves nothing unread. No call takes more than three seconds, here in native code.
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
	within := func(op string, start time.Time) {
		t.Helper()
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s took %s", op, took)
		}
	}
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	built, err := p.Build(build)
	if err != nil {
		t.Fatal(err)
	}
	within("build", start)
	if len(built.Files) == 0 || len(built.NotDone) != 0 {
		t.Fatalf("build: %d files, not done %+v", len(built.Files), built.NotDone)
	}
	// held answers compare over one tsconfig.json of the project's own.
	held := func(config []byte) wire.CompareResponse {
		t.Helper()
		own := []wire.File{{Path: "tsconfig.json", Data: wire.Bytes{Data: config}}}
		start := time.Now()
		got, err := p.Compare(wire.CompareRequest{ToolVersion: build.ToolVersion, Packages: build.Packages, Own: own})
		if err != nil {
			t.Fatal(err)
		}
		within("compare", start)
		if len(got.Missing) != 0 || len(got.Unread) != 0 {
			t.Errorf("over %s: missing %+v, unread %+v", config, got.Missing, got.Unread)
		}
		return got
	}
	if got := held([]byte(`{"extends":"` + targetFrom("") + `"}`)); len(got.Lines) != 0 {
		t.Errorf("lines %+v", got.Lines)
	}
	// Over the built options written as the project's own, every rule is answered, so no line above says something.
	asked := 0
	for _, e := range build.Packages[0].Entries {
		asked += len(e.Rules)
	}
	lines := held([]byte(built.Files[0].Text)).Lines
	for _, l := range lines {
		if l.Verdict != "covered" {
			t.Errorf("%q is %s: ours %s, theirs %s", l.Rule, l.Verdict, l.Ours, l.Theirs)
		}
	}
	if len(lines) != asked || built.Files[0].Path != "tsconfig.json" {
		t.Errorf("over %s: %d lines for %d rules", built.Files[0].Path, len(lines), asked)
	}
	// And one option the project weakens is said.
	if got := held([]byte(`{"compilerOptions":{"strict":false}}`)); len(got.Lines) == 0 || got.Lines[0].Verdict != "weaker" {
		t.Errorf("over strict false: %+v", got.Lines)
	}
	if n := len(build.Packages[0].Entries); n < 15 {
		t.Errorf("the request holds %d entries", n)
	}
}
