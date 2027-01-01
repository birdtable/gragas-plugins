package main

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The fixture analyzers module, testdata/analyzers, is used by the tests only: the manifest names no module, and the
// plugin reads the analyzers from the project's own tools/go.mod. vetlint flags a call of bad(). The reports below are
// what `go vet -json -vettool=<vetlint> ./...` prints over the two examples, at the lines of the files.

// TestFixtureAnalyzersFlagTheBadExampleAndPassTheGoodOne holds that the report over bad.go is one error at the call and
// the report over good.go is a clean run.
func TestFixtureAnalyzersFlagTheBadExampleAndPassTheGoodOne(t *testing.T) {
	bad := "# example.test/analyzers/vetlint/example\n{\"example.test/analyzers/vetlint/example\": {\"vetlint\": [{\"posn\": \"/scratch/vetlint/example/bad.go:5:15\", \"message\": \"call of bad\"}]}}\n"
	resp, err := GoVet{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/scratch", Config: []wire.Config{}, Have: []wire.Result{ran(0, `{"Dir": "/scratch/vetlint/example", "GoFiles": ["bad.go", "good.go"]}`, ""), vetted(ran(0, "", bad))}}, Fixtures: []string{"vetlint/example/bad.go", "vetlint/example/good.go"}})
	if err != nil || !resp.Ran || len(resp.Findings) != 1 || resp.Findings[0].Path != "vetlint/example/bad.go" || resp.Findings[0].Line != 5 {
		t.Fatalf("bad example: %+v, %v", resp, err)
	}
	list := ran(0, `{"Dir": "/scratch/vetlint/example", "GoFiles": ["bad.go", "good.go"]}`, "")
	if got := findingsOver(list, ran(0, "", clean), "vetlint/example/good.go"); !got.Ran || len(got.Findings) != 0 {
		t.Fatalf("good example: %+v", got)
	}
}

// TestFixtureExamplesAreWhatTheReportsSay holds the recorded line to the file: line 5 of bad.go calls bad(), and good.go
// never does.
func TestFixtureExamplesAreWhatTheReportsSay(t *testing.T) {
	bad := read1(t, bundle+"/testdata/analyzers/vetlint/example/bad.go")
	if l := strings.Split(bad, "\n"); len(l) < 5 || !strings.Contains(l[4], "bad()") {
		t.Errorf("bad.go line 5 is not the call of bad()")
	}
	if strings.Contains(read1(t, bundle+"/testdata/analyzers/vetlint/example/good.go"), "bad()") {
		t.Errorf("good.go calls bad()")
	}
}

func read1(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
