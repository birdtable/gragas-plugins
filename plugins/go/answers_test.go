package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const mod = "module example.test/tools\n\ngo 1.27\n\ntool example.test/analyzers/cmd/vetlint\n"

func read(files ...wire.File) wire.Result {
	return wire.Result{Round: 0, Step: 0, Kind: wire.KindRead, Files: files}
}

func file(p, text string) wire.File { return wire.File{Path: p, Data: wire.Bytes{Data: []byte(text)}} }

func ran(exit int, stdout, stderr string) wire.Result {
	cut := false
	return wire.Result{Round: 1, Step: 0, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

func plan(round int, have ...wire.Result) wire.PlanRequest {
	return wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "1.27.5", Scratch: "/scratch", Config: []wire.Config{}, Have: append([]wire.Result{}, have...)},
		For: wire.ForRun, Target: "source", Round: round, Fixtures: []string{"a/a.go"}}
}

func serve(t *testing.T, op string, body any) string {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := json.Marshal(wire.Request{Contract: 4, Features: []string{}, Op: op, Body: b})
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := plugin.ServeIO(bytes.NewReader(req), &out, p); code != 0 {
		t.Fatalf("ServeIO %d", code)
	}
	return out.String()
}

// TestPlanReadsToolsGoMod: round 0 reads the two files of the project's tools folder and the placed file, and nothing else.
func TestPlanReadsToolsGoMod(t *testing.T) {
	got, err := GoVet{}.Plan(plan(0))
	if err != nil || got.Final || len(got.Steps) != 3 || got.Steps[0].Read.Glob != "tools/go.mod" || got.Steps[1].Read.Glob != "tools/go.sum" || got.Steps[2].Read.Glob != placedAt {
		t.Fatalf("round 0 is %+v, %v", got, err)
	}
}

// TestPlanAsksGoToolForTheBuild: round 1 asks go list for the files go analyses, then runs `go tool -n <name>` with the two files placed, the name the last element
// of the one tool line.
func TestPlanAsksGoToolForTheBuild(t *testing.T) {
	got, err := GoVet{}.Plan(plan(1, read(file("tools/go.mod", mod), file("tools/go.sum", "example.test/analyzers v1.2.3 h1:abc=\n"), file(placedAt, `{"on": ["vetlint"], "flags": {}}`))))
	if err != nil || got.Final || len(got.Steps) != 2 {
		t.Fatalf("round 1 is %+v, %v", got, err)
	}
	list := got.Steps[0].Run
	if want := "go list -json=Dir,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,SFiles ./..."; list.Program+" "+strings.Join(list.Argv, " ") != want || len(list.Place) != 2 || list.Level != wire.LevelIsolated {
		t.Fatalf("round 1 first runs %s %v at %s, placing %d files; want %s, as the vet", list.Program, list.Argv, list.Level, len(list.Place), want)
	}
	run := got.Steps[1].Run
	if want := "go tool -modfile=tools/go.mod -n example.test/analyzers/cmd/vetlint"; run.Program+" "+strings.Join(run.Argv, " ") != want || len(run.Place) != 2 {
		t.Fatalf("round 1 runs %s %v, placing %d files; want %s and two", run.Program, run.Argv, len(run.Place), want)
	}
}

// TestPlanRunsGoVetWithTheBuild: round 2 is final and runs go vet with the path go tool -n printed.
func TestPlanRunsGoVetWithTheBuild(t *testing.T) {
	got, err := GoVet{}.Plan(plan(2, read(file("tools/go.mod", mod), file(placedAt, `{"on": ["vetlint"], "flags": {}}`)), ran(0, "/cache/vetlint\n", "")))
	if err != nil || !got.Final {
		t.Fatalf("round 2 is %+v, %v", got, err)
	}
	if want := "go vet -json -vettool=/cache/vetlint -vetlint=true ./..."; got.Steps[0].Run.Program+" "+strings.Join(got.Steps[0].Run.Argv, " ") != want {
		t.Fatalf("round 2 runs %v, want %s", got.Steps[0].Run.Argv, want)
	}
}

// TestToolName: go tool is asked for the one tool line by its whole path, never by a last element, which Go's own tools
// answer to first; none, several, and a path that reads as one of Go's own are refused.
func TestToolName(t *testing.T) {
	for in, want := range map[string]string{
		mod: "example.test/analyzers/cmd/vetlint",
		"tool (\n\texample.test/a/cmd/vet // c\n)\n": "example.test/a/cmd/vet",
		"tool example.test/lint/v2\n":                "example.test/lint/v2",
		"tool example.test\n":                        "example.test",
	} {
		if got, err := toolName(in, ""); err != nil || got != want {
			t.Errorf("toolName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"module x\n", "tool a/x\ntool a/y\n", "tool (\n\ta/x\n\ta/y\n)\n", "tool vet\n"} {
		if got, err := toolName(in, ""); err == nil {
			t.Errorf("toolName(%q) = %q, want a refusal", in, got)
		}
	}
	if got, err := toolName("tool vet\n", "vet"); err == nil {
		t.Errorf("a named build of one word: %q, want a refusal", got)
	}
}

// TestPlanRefuses: a go.mod with no tool line is refused, a plan for the config is unsupported, and a run with no
// fixture is refused.
func TestPlanRefuses(t *testing.T) {
	if _, err := (GoVet{}).Plan(plan(1, read(file("tools/go.mod", "module x\n")))); err == nil {
		t.Error("a go.mod with no tool line was planned")
	}
	req := plan(0)
	req.For = wire.ForConfig
	got, err := (GoVet{}).Plan(req)
	if err != nil || !got.Final || len(got.Steps) != 0 {
		t.Errorf("a plan for no config is one round with no step: %+v, %v", got, err)
	}
	req.Config = []wire.Config{{Path: "x.cfg", Data: &wire.Bytes{Data: []byte("a")}}}
	_, err = (GoVet{}).Plan(req)
	var re *wire.Error
	if !errors.As(err, &re) || re.Path != "/config/0/data" {
		t.Errorf("a config was not refused at its data: %v", err)
	}
	req = plan(0)
	req.Fixtures = nil
	if _, err := (GoVet{}).Plan(req); err == nil {
		t.Error("a run with no fixture was planned")
	}
}

// clean is the report of a package with nothing to say.
const clean = "# example.test/p\n{}\n"

const report = `# example.test/p
{
	"example.test/p": {
		"vetlint": [{"posn": "/scratch/a/a.go:7:2", "message": "call of bad"}]
	}
}
`

// listed is go list's answer, at round 1: the package a, with a.go.
func listed() wire.Result { return ran(0, `{"Dir": "/scratch/a", "GoFiles": ["a.go"]}`, "") }

// vetted is a run's result as the vet's, at round 2.
func vetted(r wire.Result) wire.Result {
	r.Round = 2
	return r
}

// findingsOver is the answer to a run of go list and then of go vet over the fixtures.
func findingsOver(list, vet wire.Result, fixtures ...string) wire.FindingsResponse {
	resp, err := GoVet{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/scratch", Config: []wire.Config{}, Have: []wire.Result{list, vetted(vet)}}, Fixtures: fixtures})
	if err != nil {
		panic(err)
	}
	return resp
}

func findings(vet wire.Result) wire.FindingsResponse { return findingsOver(listed(), vet, "a/a.go") }

// TestFindingsReadTheReport: a diagnostic is an error keyed by its analyzer, at its project path, line and column.
func TestFindingsReadTheReport(t *testing.T) {
	got := findings(ran(0, "", report))
	if !got.Ran || len(got.Findings) != 1 {
		t.Fatalf("got %+v", got)
	}
	if f := got.Findings[0]; f.Key != "vetlint" || f.Path != "a/a.go" || f.Line != 7 || f.Column != 2 || f.Severity != wire.SeverityError || f.Message != "call of bad" {
		t.Fatalf("finding %+v", f)
	}
}

// TestACleanRunHasNoFindings: a run that exits 0 with nothing to say ran and found none.
func TestACleanRunHasNoFindings(t *testing.T) {
	for name, r := range map[string]wire.Result{"stderr": ran(0, "", clean), "stdout": ran(0, "{}\n", "# example.test/p\n")} {
		if got := findings(r); !got.Ran || len(got.Findings) != 0 {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// TestARunWithNoReportDidNotRun: an exit 0 with no report object on either stream says nothing about what was found.
func TestARunWithNoReportDidNotRun(t *testing.T) {
	for name, r := range map[string]wire.Result{"nothing": ran(0, "", ""), "a package line alone": ran(0, "", "# example.test/p\n")} {
		if got := findings(r); got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, "no report") {
			t.Errorf("%s: a run with no report read as clean: %+v", name, got)
		}
	}
}

// TestAFailedRunDidNotRun: go vet exits non-zero for a failure (a package that does not build, a tool that cannot
// start), and then its report is not a clean run.
func TestAFailedRunDidNotRun(t *testing.T) {
	if got := findings(ran(1, "", "go: no such tool\n"+report)); got.Ran || !strings.Contains(got.Why, "did not finish") || len(got.Findings) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// TestAFailedExitIsNeverClean: the exit check alone holds a failed go vet whose stderr parses: an empty stderr (a killed
// or crashed go vet) and a whole report beside a non-zero exit. Each is a failed run read as clean if the exit is not read.
func TestAFailedExitIsNeverClean(t *testing.T) {
	for name, r := range map[string]wire.Result{"empty stderr": ran(1, "", ""), "a report": ran(1, "", report)} {
		if got := findings(r); got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, "did not finish") {
			t.Errorf("%s: a failed run read as clean: %+v", name, got)
		}
	}
}

// TestAFailedAnalyzerDidNotRun: with -json an analyzer that fails is {"error": ...} in the report and go vet exits 0.
func TestAFailedAnalyzerDidNotRun(t *testing.T) {
	failed := "# example.test/p\n{\"example.test/p\": {\"vetlint\": {\"error\": \"boom\"}}}\n"
	got := findings(ran(0, "", failed))
	if got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, "vetlint") || !strings.Contains(got.Why, "example.test/p") {
		t.Fatalf("a failed analyzer read as clean: %+v", got)
	}
}

// TestAReportThatCannotBeReadDidNotRun: text that is no report object, on either stream, is not a clean run.
func TestAReportThatCannotBeReadDidNotRun(t *testing.T) {
	for name, r := range map[string]wire.Result{
		"words on stderr":            ran(0, "{}\n", "go: downloading x\n"),
		"words on stdout":            ran(0, "boom\n", clean),
		"a closing brace after one":  ran(0, "{}\n}", ""),
		"a report cut off on stdout": ran(0, "{\"example.test/p\": {", ""),
	} {
		if got := findings(r); got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, "not JSON") {
			t.Errorf("%s: an unread report read as clean: %+v", name, got)
		}
	}
}

// TestACutReportDidNotRun: a report cut short is not the whole run.
func TestACutReportDidNotRun(t *testing.T) {
	r := ran(0, "", report)
	cut := true
	r.Cut = &cut
	if got := findings(r); got.Ran {
		t.Fatalf("got %+v", got)
	}
}

// TestTheServedAnswersAreStable: the same request is the same bytes, and a config plan is answered unsupported.
func TestTheServedAnswersAreStable(t *testing.T) {
	req := plan(0)
	if a, b := serve(t, "plan", req), serve(t, "plan", req); a != b || !strings.Contains(a, "tools/go.mod") {
		t.Fatalf("plan answers differ or miss the read: %s | %s", a, b)
	}
	for op, body := range map[string]any{
		"entries": wire.EntriesRequest{Gathered: plan(0).Gathered, Target: "source"},
		"rank":    wire.RankRequest{ToolVersion: "1.27.5", Pairs: []wire.Pair{{Key: "a", Aspect: wire.AspectValue, Preset: wire.Value("1"), Found: wire.Value("2")}}},
	} {
		if got := serve(t, op, body); !strings.Contains(got, "unsupported") {
			t.Errorf("%s answered %s, want unsupported", op, got)
		}
	}
}

// TestGoSumOfAnyOtherShapeIsRefused: round 1 reads tools/go.sum as go does, three fields a line, and a line of any other
// shape is refused naming it, where a well-formed file is planned.
func TestGoSumOfAnyOtherShapeIsRefused(t *testing.T) {
	good := "example.test/analyzers v1.2.3 h1:abc=\nexample.test/analyzers v1.2.3/go.mod h1:def=\n"
	if _, err := (GoVet{}).Plan(plan(1, read(file("tools/go.mod", mod), file("tools/go.sum", good), file(placedAt, `{"on": ["vetlint"], "flags": {}}`)))); err != nil {
		t.Fatalf("a well-formed go.sum was refused: %v", err)
	}
	for name, sum := range map[string]string{
		"two fields":  "example.test/analyzers v1.2.3\n",
		"four fields": "example.test/analyzers v1.2.3 h1:abc= extra\n",
		"no h1":       "example.test/analyzers v1.2.3 sha256:abc=\n",
		"bad version": "example.test/analyzers 1.2.3 h1:abc=\n",
		"second line": good + "garbage\n",
	} {
		_, err := (GoVet{}).Plan(plan(1, read(file("tools/go.mod", mod), file("tools/go.sum", sum))))
		var re *wire.Error
		if !errors.As(err, &re) || !strings.Contains(re.Message, "tools/go.sum line") {
			t.Errorf("%s: want a refusal naming the line, got %v", name, err)
		}
	}
}

// TestToolLineIsReadAsGoReadsIt: x/mod/modfile reads the go.mod, so a quoted path is the path and a go.mod that is not one
// is refused.
func TestToolLineIsReadAsGoReadsIt(t *testing.T) {
	if got, err := toolName("module x\n\ntool \"example.test/a/cmd/quoted\"\n", ""); err != nil || got != "example.test/a/cmd/quoted" {
		t.Errorf("quoted tool line: %q, %v", got, err)
	}
	if got, err := toolName("module x\ntool (\n", ""); err == nil {
		t.Errorf("an unclosed block was read as %q", got)
	}
}

// TestAFileGoLeftOutDidNotRun: go vet exits 0 over the files it has left, so a .go fixture go list does not name ends
// the run as not run, naming the file, beside a good file that was analysed. These are what go leaves out of ./...: a
// build line, a _GOOS name, a leading underscore, a testdata folder and a nested module.
func TestAFileGoLeftOutDidNotRun(t *testing.T) {
	for name, left := range map[string]string{
		"a build line":      "a/tagged.go",
		"a _GOOS name":      "a/a_windows.go",
		"an underscore":     "a/_a.go",
		"a testdata folder": "a/testdata/a.go",
		"a nested module":   "nested/a.go",
		"an assembly file":  "a/a_windows.s",
	} {
		got := findingsOver(listed(), ran(0, "", ""), "a/a.go", left)
		if got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, "did not analyse "+left) {
			t.Errorf("%s: a file go left out read as clean: %+v", name, got)
		}
	}
}

// TestEveryKindOfGoFileListedIsAnalysed: a test file of either package and a cgo file that go list names are read, and a
// fixture that is not Go is not asked for.
func TestEveryKindOfGoFileListedIsAnalysed(t *testing.T) {
	list := ran(0, `{"Dir": "/scratch/a", "GoFiles": ["a.go"], "CgoFiles": ["c.go"], "TestGoFiles": ["a_test.go"]}`+
		"\n"+`{"Dir": "/scratch/b", "XTestGoFiles": ["x_test.go"]}`, "")
	got := findingsOver(list, ran(0, "", clean), "a/a.go", "./a/c.go", "a/a_test.go", "b/x_test.go", "go.mod")
	if !got.Ran {
		t.Fatalf("got %+v", got)
	}
}

// TestAListThatCannotBeReadDidNotRun: without go list's whole answer the files go vet read are not known.
func TestAListThatCannotBeReadDidNotRun(t *testing.T) {
	cut := listed()
	yes := true
	cut.Cut = &yes
	for name, list := range map[string]wire.Result{"failed": ran(1, "", "go: broken\n"), "cut": cut, "not JSON": ran(0, "{", "")} {
		if got := findingsOver(list, ran(0, "", ""), "a/a.go"); got.Ran || !strings.Contains(got.Why, "go list") {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

// TestAWindowsScratchFolder holds the request's C:/s against the C:\s that go prints, in go list's folders and in the
// report's positions.
func TestAWindowsScratchFolder(t *testing.T) {
	report := "# p\n" + `{"p": {"vetlint": [{"posn": "C:\\s\\a\\a.go:5:15", "message": "call of bad"}]}}` + "\n"
	list := ran(0, `{"Dir": "C:\\s\\a", "GoFiles": ["a.go"]}`, "")
	got, err := GoVet{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "C:/s", Config: []wire.Config{}, Have: []wire.Result{list, vetted(ran(0, "", report))}}, Fixtures: []string{"a/a.go"}})
	if err != nil || !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "a/a.go" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

// TestAResolvedScratchNameDidNotRun: a folder go prints by another name is not known to be the scratch folder.
func TestAResolvedScratchNameDidNotRun(t *testing.T) {
	got := findingsOver(ran(0, `{"Dir": "/private/scratch/a", "GoFiles": ["a.go"]}`, ""), ran(0, "", ""), "a/a.go")
	if got.Ran || !strings.Contains(got.Why, "not under the scratch folder") {
		t.Fatalf("got %+v", got)
	}
}
