package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func folderFiles(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("pairs/%d/bad.go", i))
	}
	return out
}

func runRequest(files []string, round int) wire.PlanRequest {
	return wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "2.15.0", Config: []wire.Config{cfg(".golangci.yml", noConfig)}},
		For:      wire.ForRun, Target: "source", Round: round, Fixtures: files,
	}
}

// TestARunIsOneFolderAStep: the tool takes named files of one folder, so each step names one folder's, sixteen steps a
// round, until every folder has its run.
func TestARunIsOneFolderAStep(t *testing.T) {
	p := newTest(t)
	for _, c := range []struct {
		folders int
		rounds  []int
	}{{1, []int{2}}, {15, []int{16}}, {16, []int{16, 1}}, {47, []int{16, 16, 16}}} {
		files := append(folderFiles(c.folders), "pairs/0/helper.go")
		var named []string
		for round, want := range c.rounds {
			r, err := p.Plan(runRequest(files, round))
			if err != nil {
				t.Fatalf("%d folders, round %d: %v", c.folders, round, err)
			}
			if len(r.Steps) != want || r.Final != (round == len(c.rounds)-1) {
				t.Fatalf("%d folders, round %d: %d steps, final %t", c.folders, round, len(r.Steps), r.Final)
			}
			steps := r.Steps
			if round == 0 {
				if steps[0].Read == nil || steps[0].Read.Glob != "**/*.go" {
					t.Fatalf("%d folders: the first step reads no named file: %+v", c.folders, steps[0])
				}
				steps = steps[1:]
			}
			for _, s := range steps {
				var of []string
				for _, a := range s.Run.Argv {
					if strings.HasSuffix(a, ".go") {
						of = append(of, strings.TrimPrefix(a, "{scratch}/"))
					}
				}
				if len(foldersOf(of)) != 1 {
					t.Fatalf("a step names more than one folder: %q", of)
				}
				named = append(named, of...)
			}
		}
		slices.Sort(named)
		slices.Sort(files)
		if !slices.Equal(named, files) {
			t.Fatalf("%d folders: the steps name %q, not %q", c.folders, named, files)
		}
	}
}

// TestMoreFoldersThanAReadHoldsAreRefused: none is left out in silence.
func TestMoreFoldersThanAReadHoldsAreRefused(t *testing.T) {
	for _, n := range []int{48, 63} {
		if _, err := newTest(t).Plan(runRequest(folderFiles(n), 0)); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d folders", n)) {
			t.Fatalf("%d folders: %v", n, err)
		}
	}
}

func ran(step, exit int, stderr string, results ...[2]string) wire.Result {
	var all []string
	for _, r := range results {
		all = append(all, fmt.Sprintf(`{"ruleId":%q,"level":"error","message":{"text":"m"},"locations":[{"physicalLocation":{"artifactLocation":{"uri":%q},"region":{"startLine":1}}}]}`, r[0], r[1]))
	}
	cut := false
	return wire.Result{
		Step: step, Kind: wire.KindRun, Exit: &exit, Cut: &cut, Files: []wire.File{},
		Stderr: &wire.Bytes{Data: []byte(stderr)},
		Stdout: &wire.Bytes{Data: []byte(`{"version":"2.1.0","runs":[{"tool":{"driver":{"name":"golangci-lint"}},"results":[` + strings.Join(all, ",") + `]}]}`)},
	}
}

func findingsOf(t *testing.T, files []string, have ...wire.Result) wire.FindingsResponse {
	t.Helper()
	// Each named file as the read step gives it back, with no build line.
	read := wire.Result{Kind: wire.KindRead}
	for _, f := range files {
		read.Files = append(read.Files, wire.File{Path: f, Data: wire.Bytes{Data: []byte("package a\n")}})
	}
	have = append([]wire.Result{read}, have...)
	r, err := newTest(t).Findings(wire.FindingsRequest{Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Have: have}, Fixtures: files})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFindingsAreEveryRuns(t *testing.T) {
	r := findingsOf(t, []string{"a/bad.go", "b/bad.go"},
		ran(0, 1, "", [2]string{"errcheck", "a/bad.go"}),
		ran(1, 1, "", [2]string{"typecheck", "b/bad.go"}, [2]string{"revive", "b/bad.go"}))
	if !r.Ran || len(r.Findings) != 3 || r.Findings[0].Path != "a/bad.go" || r.Findings[2].Key != "revive" {
		t.Fatalf("%+v", r)
	}
}

// TestAFolderThatDoesNotCompileIsNotClean: the tool runs no other linter over it, so it was not linted.
func TestAFolderThatDoesNotCompileIsNotClean(t *testing.T) {
	r := findingsOf(t, []string{"a/good.go", "b/good.go"},
		ran(0, 0, ""),
		ran(1, 1, "", [2]string{"typecheck", "b/good.go"}))
	if r.Ran || len(r.Findings) != 0 || r.Why != "typecheck: m (b/good.go)" {
		t.Fatalf("%+v", r)
	}
	// A run over the whole project names no file, and reports the type errors as findings.
	if r := findingsOf(t, nil, ran(0, 1, "", [2]string{"typecheck", "b/good.go"})); !r.Ran || len(r.Findings) != 1 {
		t.Fatalf("%+v", r)
	}
}

// TestAFileThatIsNotGoDidNotRun: the tool cannot be given it by name, so nothing is run and the answer names it.
func TestAFileThatIsNotGoDidNotRun(t *testing.T) {
	files := []string{"a/bad.go", "b/bad.mod"}
	p, err := newTest(t).Plan(runRequest(files, 0))
	if err != nil || len(p.Steps) != 0 || !p.Final {
		t.Fatalf("%+v %v", p, err)
	}
	if r := findingsOf(t, files); r.Ran || !strings.HasPrefix(r.Why, "b/bad.mod: not a .go file") {
		t.Fatalf("%+v", r)
	}
}

// TestAGoModIsLintedThroughItsFolder: the tool takes no go.mod by name, so its folder is what the run names, and a
// finding there counts at the go.mod.
func TestAGoModIsLintedThroughItsFolder(t *testing.T) {
	for _, c := range []struct {
		files []string
		arg   string
	}{{[]string{"a.go", "go.mod"}, "{scratch}/a.go"}, {[]string{"sub/go.mod", "sub/a.go"}, "{scratch}/sub"}} {
		p, err := newTest(t).Plan(runRequest(c.files, 0))
		if err != nil || len(p.Steps) != 2 {
			t.Fatalf("%v: %+v %v", c.files, p, err)
		}
		argv := p.Steps[1].Run.Argv
		if argv[len(argv)-1] != c.arg || slices.ContainsFunc(argv, func(a string) bool { return strings.HasSuffix(a, "go.mod") || strings.HasSuffix(a, "/.") }) {
			t.Fatalf("%v: %v", c.files, argv)
		}
	}
	lone, err := newTest(t).Plan(runRequest([]string{"go.mod"}, 0))
	if err != nil || len(lone.Steps) != 0 || !lone.Final {
		t.Fatalf("%+v %v", lone, err)
	}
	if r := findingsOf(t, []string{"go.mod"}); r.Ran || !strings.HasPrefix(r.Why, "go.mod: ") {
		t.Fatalf("%+v", r)
	}
	files := []string{"a.go", "go.mod"}
	red := findingsOf(t, files, ran(0, 1, "", [2]string{"gomoddirectives", "go.mod"}))
	if !red.Ran || len(red.Findings) != 1 || red.Findings[0].Path != "go.mod" || red.Findings[0].Key != "gomoddirectives" {
		t.Fatalf("%+v", red)
	}
	if clean := findingsOf(t, files, ran(0, 0, "")); !clean.Ran || len(clean.Findings) != 0 {
		t.Fatalf("%+v", clean)
	}
}

func TestAFailedRunSaysTheToolsOwnError(t *testing.T) {
	stderr := "level=warning msg=\"[config_reader] a warning\"\n" +
		"level=error msg=\"Running error: context loading failed: named files must be .go files: ./b/bad.mod\"\n"
	r := findingsOf(t, []string{"a/bad.go", "b/bad.go"}, ran(0, 0, ""), ran(1, 3, stderr))
	if r.Ran || r.Why != "exit 3: context loading failed: named files must be .go files: ./b/bad.mod" {
		t.Fatalf("%+v", r)
	}
}

// The tool keeps 50 findings of a linter and 3 alike unless it is told 0, and the flags win over the config, so a run
// reports every finding whatever the project's file says.
func TestARunReportsEveryFinding(t *testing.T) {
	for _, files := range [][]string{nil, {"a/x.go", "b/y.go"}} {
		p, err := newTest(t).Plan(runRequest(files, 0))
		if err != nil || len(p.Steps) == 0 {
			t.Fatalf("%+v %v", p, err)
		}
		for _, s := range p.Steps {
			if s.Run == nil {
				continue
			}
			for _, flag := range []string{"--max-issues-per-linter=0", "--max-same-issues=0", "--uniq-by-line=false"} {
				if !slices.Contains(s.Run.Argv, flag) {
					t.Errorf("%q: no %s in %q", files, flag, s.Run.Argv)
				}
			}
		}
	}
	var results [][2]string
	for i := range 60 {
		results = append(results, [2]string{"errcheck", fmt.Sprintf("a/%d.go", i)})
	}
	for range 5 {
		results = append(results, [2]string{"revive", "a/x.go"})
	}
	if r := findingsOf(t, nil, ran(0, 1, "", results...)); len(r.Findings) != 65 {
		t.Errorf("%d findings, want 65", len(r.Findings))
	}
}

// TestEveryCopyOfAPlanHasItsOwnName: gragas places a file only where none is, and every step of a read is in one scratch
// folder, so two steps that place one name stop the read. Each step loads the copy it places, in every round.
func TestEveryCopyOfAPlanHasItsOwnName(t *testing.T) {
	const built = `{"version":"2","run":{"relative-path-mode":"gitroot"}}`
	p := newTest(t)
	for _, c := range []struct {
		folders, rounds int
		configs         []string
	}{{1, 1, []string{".golangci.yml"}}, {2, 1, []string{".golangci.yml"}}, {16, 2, []string{".golangci.yml"}},
		{2, 1, []string{"a.yml", "b.yml"}}} {
		placed := map[string]bool{}
		runs := 0
		for round := range c.rounds {
			req := runRequest(folderFiles(c.folders), round)
			req.Config = nil
			for _, at := range c.configs {
				req.Config = append(req.Config, cfg(at, built))
			}
			r, err := p.Plan(req)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range r.Steps {
				if s.Run == nil {
					continue
				}
				runs++
				if len(s.Run.Place) != 1 {
					t.Fatalf("%d folders, %v: a step places %v", c.folders, c.configs, s.Run.Place)
				}
				name := s.Run.Place[0].Path
				if placed[name] {
					t.Errorf("%d folders, %v: %s is placed twice", c.folders, c.configs, name)
				}
				placed[name] = true
				if !slices.Contains(s.Run.Argv, "{scratch}/"+name) {
					t.Errorf("%d folders, %v: the step places %s and does not load it: %q", c.folders, c.configs, name, s.Run.Argv)
				}
			}
		}
		if runs != c.folders || !placed[fixtureConfig] {
			t.Errorf("%d folders, %v: %d runs, placed %v", c.folders, c.configs, runs, placed)
		}
	}
}

// TestAFixtureRunsCopyCountsFromTheRunsFolder holds the copy of the built file a fixture run is given to one line.
func TestAFixtureRunsCopyCountsFromTheRunsFolder(t *testing.T) {
	root, err := document([]byte(`{"version":"2"}`))
	if err != nil {
		t.Fatal(err)
	}
	built, err := rootPaths(root, builtPathMode)
	if err != nil {
		t.Fatal(err)
	}
	const at = ".gragas/presets/golangci-lint/.golangci.yml"
	req := runRequest([]string{"pairs/a/bad.go"}, 0)
	req.Config = []wire.Config{cfg(at, string(built))}
	r, err := newTest(t).Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	run := r.Steps[len(r.Steps)-1].Run
	if !slices.Contains(run.Argv, "{scratch}/"+fixtureConfig) || slices.Contains(run.Argv, "{scratch}/"+at) || len(run.Place) != 1 || run.Place[0].Path != fixtureConfig {
		t.Fatalf("the run does not load the copy: %v, placed %v", run.Argv, run.Place)
	}
	was, is := strings.Split(string(built), "\n"), strings.Split(string(run.Place[0].Data.Data), "\n")
	var differ []string
	for i := range min(len(was), len(is)) {
		if was[i] != is[i] {
			differ = append(differ, strings.TrimSpace(was[i])+" -> "+strings.TrimSpace(is[i]))
		}
	}
	if want := []string{`"relative-path-mode": "gitroot" -> "relative-path-mode": "wd"`}; len(was) != len(is) || !slices.Equal(differ, want) {
		t.Errorf("the copy differs by %q", differ)
	}
}

// TestARunLoadsThePluginsWritingOfEveryConfig: the tool's cache is kept between runs, and its key holds a linter's
// settings and not the file they came from. So a run, over named files or the whole project, loads the config as the
// plugin writes it, a .yml beside the file with each number as JSON has it, never the file as it was written. Risk: a
// number read two ways, and an answer of one reading given to the other.
func TestARunLoadsThePluginsWritingOfEveryConfig(t *testing.T) {
	const six = `{"version":"2","linters":{"settings":{"revive":{"rules":[{"name":"argument-limit","arguments":[6.0]}]}}}}`
	p := newTest(t)
	for _, at := range []string{"sub/project.json", ".golangci.yml"} {
		for name, files := range map[string][]string{"named files": {"a.go"}, "the whole project": nil} {
			req := runRequest(files, 0)
			req.Config = []wire.Config{cfg(at, six)}
			r, err := p.Plan(req)
			if err != nil {
				t.Fatal(err)
			}
			runs := 0
			for _, s := range r.Steps {
				if s.Run == nil {
					continue
				}
				runs++
				copied := path.Join(path.Dir(at), fixtureConfig)
				if slices.Contains(s.Run.Argv, "{scratch}/"+at) || !slices.Contains(s.Run.Argv, "{scratch}/"+copied) || len(s.Run.Place) != 1 || s.Run.Place[0].Path != copied {
					t.Fatalf("%s, %s: the run loads %q and places %v, want %s", at, name, s.Run.Argv, s.Run.Place, copied)
				}
				if text := string(s.Run.Place[0].Data.Data); strings.Contains(text, "6.0") || !strings.Contains(text, "6") {
					t.Errorf("%s, %s: the copy holds the number as written:\n%s", at, name, text)
				}
			}
			if runs != 1 {
				t.Errorf("%s, %s: %d runs, want 1", at, name, runs)
			}
		}
	}
}

// TestARunRefusesAHeaderTemplatesFile: the tool's kept cache holds the template's path and not its text, so a changed
// template would keep its old answer. A template written in the config is run.
func TestARunRefusesAHeaderTemplatesFile(t *testing.T) {
	p := newTest(t)
	for name, c := range map[string]struct {
		settings string
		refused  bool
	}{
		"a file":               {`{"template-path":"header.txt"}`, true},
		"a file, another case": {`{"Template-Path":"header.txt"}`, true},
		"a list":               {`[{"template-path":"header.txt"}]`, true},
		"a text":               {`{"template":"Copyright"}`, false},
	} {
		req := runRequest([]string{"a.go"}, 0)
		req.Config = []wire.Config{cfg(".golangci.yml", `{"version":"2","linters":{"settings":{"goheader":`+c.settings+`}}}`)}
		_, err := p.Plan(req)
		if (err != nil) != c.refused || c.refused && !strings.Contains(err.Error(), "linters.settings.goheader") {
			t.Errorf("%s: %v, want refused %v", name, err, c.refused)
		}
	}
}
