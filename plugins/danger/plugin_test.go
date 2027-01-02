package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func conf(text string) []wire.Config {
	return []wire.Config{{Path: ".gragas/presets/danger/rules.json", Data: &wire.Bytes{Data: []byte(text)}}}
}

const two = "{}\n---\n{\"dependencies\":{}}\n"

// gathered is the read of the example and the three git runs as a good git answers them.
func gathered(t *testing.T, fixture, text string) []wire.Result {
	t.Helper()
	have := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: fixture, Data: wire.Bytes{Data: []byte(text)}}}}}
	_, base, head, err := example(have, fixture)
	if err != nil {
		t.Fatal(err)
	}
	for step, out := range []string{"", "", base + "\n" + head + "\n"} {
		exit := 0
		have = append(have, wire.Result{Round: gitRound, Step: step, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(out)}})
	}
	return have
}

func planAt(round int, have []wire.Result) (wire.PlanResponse, error) {
	return Danger{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Have: have}, For: wire.ForRun, Target: "config", Round: round, Fixtures: []string{"package.json"}})
}

// TestTheGitStepsAreWordForWord: no word of a git argv comes from the example, and no step places a file.
func TestTheGitStepsAreWordForWord(t *testing.T) {
	out, err := planAt(1, gathered(t, "package.json", two)[:1])
	if err != nil || out.Final || len(out.Steps) != 3 {
		t.Fatal(out, err)
	}
	want := [][]string{
		{"-c", "core.hooksPath=/dev/null", "init", "--quiet", "--template=", "--object-format=sha1", "--initial-branch=main"},
		{"-c", "core.hooksPath=/dev/null", "--git-dir=.git", "fast-import", "--quiet", "--done"},
		{"-c", "core.hooksPath=/dev/null", "--git-dir=.git", "rev-parse", "main~1", "HEAD"},
	}
	for i, step := range out.Steps {
		if r := step.Run; r.Program != "git" || !slices.Equal(r.Argv, want[i]) || len(r.Place) != 0 || (r.Stdin != nil) != (i == 1) {
			t.Errorf("step %d is %s %q", i, r.Program, r.Argv)
		}
	}
}

// TestAPlanRunsDangerOverTheExample: the base it names is the example's, and the rule file is the one file placed.
func TestAPlanRunsDangerOverTheExample(t *testing.T) {
	have := gathered(t, "package.json", two)
	out, err := planAt(2, have)
	if err != nil || !out.Final || len(out.Steps) != 1 {
		t.Fatal(out, err)
	}
	_, base, _, err := example(have, "package.json")
	if err != nil || len(base) != 40 {
		t.Fatal(base, err)
	}
	run := out.Steps[0].Run
	want := []string{"local", "--base", base, "--failOnErrors", "--outputJSON", "--dangerfile", "gragas-danger/dangerfile.js"}
	if !slices.Equal(run.Argv, want) {
		t.Errorf("danger runs with %v", run.Argv)
	}
	if len(run.Place) != 2 || run.Place[0].Path != "gragas-danger/dangerfile.js" ||
		run.Place[1].Path != "gragas-danger/package.json" || !json.Valid(run.Place[1].Data.Data) {
		t.Errorf("the run places %+v", run.Place)
	}
}

// TestAnExampleGitCannotCarryIsRefused: a path the stream would not carry as written, and one document.
func TestAnExampleGitCannotCarryIsRefused(t *testing.T) {
	for _, bad := range []string{"node_modules/x/package.json", "gragas-danger/package.json", "../package.json", "a/.git/package.json", "*.json",
		"a\nb/package.json", "a\tb/package.json", "a\"b/package.json", "a\x7f/package.json", "a\u0085/go.mod",
		"babel.config.js", "babel.config.json", ".babelrc", "web/.babelrc.js", "package.json/x", "Package.json"} {
		if _, err := fixture([]string{bad}); err == nil {
			t.Errorf("%q is taken", bad)
		}
	}
	for _, good := range []string{"package.json", "web/package.json", "go.mod", "svc/go.mod"} {
		if _, err := fixture([]string{good}); err != nil {
			t.Errorf("%q is refused: %v", good, err)
		}
	}
	have := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: "package.json", Data: wire.Bytes{Data: []byte("{}\n")}}}}}
	if _, err := planAt(1, have); err == nil {
		t.Error("an example of one document is planned")
	}
	have[0].Files[0].Data = wire.Bytes{Data: []byte(strings.Repeat("a", maxStream) + "\n---\nb\n")}
	if _, err := planAt(1, have); err == nil {
		t.Error("an example over the most a step takes is planned")
	}
}

// TestAFailedGitStepIsARunThatDidNotHappen: Danger is not planned, and findings names the step.
func TestAFailedGitStepIsARunThatDidNotHappen(t *testing.T) {
	yes, bad := true, 128
	for name, c := range map[string]struct {
		change func([]wire.Result)
		names  string
	}{
		"init failed":        {func(h []wire.Result) { h[1].Exit = &bad }, "git init exited 128"},
		"fast-import failed": {func(h []wire.Result) { h[2].Exit = &bad }, "git fast-import exited 128"},
		"a step cut":         {func(h []wire.Result) { h[2].Cut = &yes }, "git fast-import was cut short"},
		"no exit":            {func(h []wire.Result) { h[3].Exit = nil }, "git rev-parse failed"},
		"a wrong sha": {func(h []wire.Result) {
			h[3].Stdout = &wire.Bytes{Data: []byte(strings.Repeat("0", 40) + "\n" + strings.Repeat("1", 40) + "\n")}
		}, "git rev-parse did not answer"},
	} {
		have := gathered(t, "package.json", two)
		c.change(have)
		if out, err := planAt(2, have); err != nil || !out.Final || len(out.Steps) != 0 {
			t.Errorf("%s: the plan goes on: %+v %v", name, out, err)
		}
		got, err := Danger{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Have: have}, Fixtures: []string{"package.json"}})
		if err != nil || got.Ran || !strings.HasPrefix(got.Why, c.names) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

// TestOnlyDangersOwnRunIsJudged: a git run is no report, whatever it prints, and where git hid the change Danger says
// so or says nothing, and neither is a clean run.
func TestOnlyDangersOwnRunIsJudged(t *testing.T) {
	judged := func(have []wire.Result) wire.FindingsResponse {
		got, err := Danger{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Have: have}, Fixtures: []string{"package.json"}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	clean := `{"fails":[],"warnings":[]}`
	have := gathered(t, "package.json", two)
	have[3].Stdout = &wire.Bytes{Data: []byte(clean)}
	if got := judged(have); got.Ran {
		t.Errorf("a git run is judged: %+v", got)
	}
	exit := 0
	ran := func(stdout string) []wire.Result {
		return append(gathered(t, "package.json", two), wire.Result{Round: dangerRound, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}})
	}
	if got := judged(ran(clean)); !got.Ran {
		t.Errorf("a clean report is not judged: %+v", got)
	}
	for name, said := range map[string]string{"no changes": "No git changes detected between head and x.\n", "silence": ""} {
		if got := judged(ran(said)); got.Ran || got.Why == "" {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestTheBuiltFileSetsTheRulesAndTheirLevel: build writes what entries and findings read back.
func TestTheBuiltFileSetsTheRulesAndTheirLevel(t *testing.T) {
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "supply.bumps.1", Target: "config", Severity: wire.SeverityWarning, Rules: []string{"supply.bumps.1"}}}
	out, err := Danger{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}}})
	// A project's run does not read the level, so a warning is named as not done.
	if err != nil || len(out.Files) != 3 || len(out.NotDone) != 1 || out.NotDone[0].What != "level" {
		t.Fatalf("%+v %v", out, err)
	}
	planned, err := planAt(2, gathered(t, "package.json", two))
	if err != nil {
		t.Fatal(err)
	}
	// The proof runs the bytes build writes, and the other placed files say no setting.
	if !slices.ContainsFunc(planned.Steps[0].Run.Place, func(f wire.File) bool {
		return f.Path == rulePath && string(f.Data.Data) == out.Files[1].Text
	}) {
		t.Error("the proof places no rule file that is the built one")
	}
	placed := append(conf(out.Files[0].Text), wire.Config{Path: ".gragas/presets/danger/run.sh", Data: &wire.Bytes{Data: []byte(out.Files[2].Text)}})
	if read, err := (Danger{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: placed}, Target: "config"}); err != nil || len(read.Entries) != 1 {
		t.Errorf("with the script beside the rules: %+v %v", read, err)
	}
	// gragas reads a project's rules from the script alone.
	alone := func(text string) (wire.EntriesResponse, error) {
		return (Danger{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: []wire.Config{{
			Path: ".gragas/presets/danger/run.sh", Data: &wire.Bytes{Data: []byte(text)}}}}, Target: "config"})
	}
	if read, err := alone(out.Files[2].Text); err != nil || len(read.Entries) != 1 || read.Entries[0].Key != "supply.bumps.1" || read.Entries[0].Severity != "warning" {
		t.Errorf("from the script alone: %+v %v", read, err)
	}
	if read, err := alone(out.Files[2].Text + "exit 0\n"); err == nil {
		t.Errorf("an edited script reads as %+v", read)
	}
	off := entry
	off.Off = true
	unsaid, err := Danger{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{off}}}})
	if err != nil || len(unsaid.NotDone) != 1 || unsaid.NotDone[0].What != "leave-out" {
		t.Errorf("a rule that is off: %+v %v", unsaid.NotDone, err)
	}
	back, err := Danger{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(out.Files[0].Text)}, Target: "config"})
	if err != nil || len(back.Entries) != 1 || back.Entries[0].Severity != wire.SeverityWarning {
		t.Fatalf("%+v %v", back, err)
	}
	exit := 1
	report := `{"fails":[{"message":"supply.bumps.1: x","file":"package.json","line":1}],"warnings":[]}`
	found, err := Danger{}.Findings(wire.FindingsRequest{
		Gathered: wire.Gathered{Config: conf(out.Files[0].Text), Have: []wire.Result{{Round: dangerRound, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(report)}}}},
		Fixtures: []string{"package.json"},
	})
	if err != nil || !found.Ran || len(found.Findings) != 1 || found.Findings[0].Severity != wire.SeverityWarning {
		t.Errorf("%+v %v", found, err)
	}
}
