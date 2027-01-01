package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit"
)

func ran(exit int, stdout string) result {
	out := blob(stdout)
	return result{Kind: "run", Exit: &exit, Stdout: &out}
}

func oneStep(int, []result) (planned, error) {
	return planned{Steps: []step{{Kind: "run", Program: "x"}}, Final: true}, nil
}

// A tool that prints fewer findings behind the block and still ends at 0 is told apart.
func TestOpenFewerFindingsAtExitZeroAreRed(t *testing.T) {
	diffs, _, err := replay("", []result{ran(0, "a\n")}, oneStep, func(step) (result, error) { return ran(0, "a\nb\n"), nil })
	if err != nil || len(diffs) != 1 || !strings.Contains(diffs[0], "stdout differs (") || !strings.Contains(diffs[0], "at byte 2") {
		t.Fatalf("%q, %v", diffs, err)
	}
	if judgeByTheJob("findings", side{}, diffs, 1, nil) == "" {
		t.Fatal("the row is not red")
	}
}

func TestOpenTheSameOutputsAreNoDifference(t *testing.T) {
	diffs, _, err := replay("", []result{ran(1, "a")}, oneStep, func(step) (result, error) { return ran(1, "a"), nil })
	if err != nil || len(diffs) != 0 {
		t.Fatalf("%q, %v", diffs, err)
	}
}

func TestOpenAStepMoreOrFewerIsRed(t *testing.T) {
	do := func(step) (result, error) { return ran(0, ""), nil }
	more, _, err := replay("", nil, oneStep, do)
	if err != nil || len(more) != 1 || !strings.Contains(more[0], "was not filed") {
		t.Fatalf("%q, %v", more, err)
	}
	second := ran(0, "")
	second.Step = 1
	fewer, _, err := replay("", []result{ran(0, ""), second}, oneStep, do)
	if err != nil || len(fewer) != 1 || !strings.Contains(fewer[0], "does not ask for it") {
		t.Fatalf("%q, %v", fewer, err)
	}
}

func TestOpenEachRoundHoldsTheRoundsBefore(t *testing.T) {
	read := result{Kind: "read", Files: []file{{Path: "a", Data: blob("b")}}}
	second := ran(0, "")
	second.Round = 1
	held := []int{}
	ask := func(round int, have []result) (planned, error) {
		held = append(held, len(have))
		if round == 0 {
			return planned{Steps: []step{{Kind: "read"}}}, nil
		}
		return planned{Steps: []step{{Kind: "run"}}, Final: true}, nil
	}
	diffs, _, err := replay("", []result{read, second}, ask, func(step) (result, error) { return ran(0, ""), nil })
	if err != nil || len(diffs) != 0 || len(held) != 2 || held[0] != 0 || held[1] != 1 {
		t.Fatalf("%q, %v, %v", diffs, held, err)
	}
}

func TestOpenAPlanThatFailsIsNotCompared(t *testing.T) {
	_, _, err := replay("", nil, func(int, []result) (planned, error) { return planned{}, errors.New("no") }, nil)
	if err == nil || !strings.HasPrefix(judgeByTheJob("entries", side{}, nil, 0, err), "not compared") {
		t.Fatal(err)
	}
}

func TestOpenRoundZeroIsWhatRecordPrints(t *testing.T) {
	first := planned{Steps: []step{{Kind: "run", Program: "eslint", Argv: []string{"-c", "{scratch}/x"}}}}
	if got := printedOtherwise("  round 0, step 0 runs eslint -c {scratch}/x\n", first); got != "" {
		t.Fatal(got)
	}
	if got := printedOtherwise("round 0, step 0 runs eslint -c other\n", first); got == "" {
		t.Fatal("another argv passes")
	}
}

func TestOpenTheFolderIsEvenedOut(t *testing.T) {
	got := moved(ran(0, "here/a/x.js"), "here/a", inTheFolder)
	if string(*got.Stdout) != "/scratch/x.js" {
		t.Fatalf("%s", *got.Stdout)
	}
}

// ended is a command that ran and ended with a code.
type ended int

func (e ended) Error() string { return "ended" }
func (e ended) ExitCode() int { return int(e) }

// plugin record without --apply ends declined, exit 6, and what it printed is the preview.
func TestOpenThePreviewEndsDeclined(t *testing.T) {
	got, err := previewed("round 0", fmt.Errorf("gragas: %w", ended(6)))
	if err != nil || got != "round 0" {
		t.Fatalf("%q, %v", got, err)
	}
	for _, other := range []error{ended(1), errors.New("not started")} {
		if _, err := previewed("", other); err == nil {
			t.Fatalf("%v passes", other)
		}
	}
}

func TestOpenACallWithNoRunStepSaysNoToolRuns(t *testing.T) {
	none := func(int, []result) (planned, error) { return planned{Final: true}, nil }
	diffs, compared, err := replay("", nil, none, nil)
	if got := judgeByTheJob("entries", side{}, diffs, compared, err); got != noTool {
		t.Fatalf("%q", got)
	}
}

func TestOpenTheStepsHaveGragasEnvironment(t *testing.T) {
	t.Setenv("CI", "true")
	t.Setenv("GITHUB_ACTIONS", "true")
	home := testkit.TempDir(t)
	got := toolEnv("p", "C", home)
	for _, want := range append(proc.HomeEnv(home), "PATH=p", "LANG=C", "GOENV=off", "GOTOOLCHAIN=local", "GOFLAGS=-modcacherw", "GOWORK=off") {
		if !slices.Contains(got, want) {
			t.Fatalf("no %s in %q", want, got)
		}
	}
	for _, kv := range got {
		if strings.HasPrefix(kv, "CI=") || strings.HasPrefix(kv, "GITHUB_") {
			t.Fatalf("%q is not gragas's", kv)
		}
	}
}

func TestOpenTimesAreLeftOutForTheirToolAlone(t *testing.T) {
	report := "file gragas-jscpd-report/jscpd-report.json"
	of := func(stream, text string) result {
		r := ran(0, "")
		if stream == "stderr" {
			b := blob(text)
			r.Stderr = &b
		} else {
			r.Files = []file{{Path: strings.TrimPrefix(stream, "file "), Data: blob(text)}}
		}
		return r
	}
	for tool, c := range map[string][3]string{
		"gitleaks": {"stderr", "12:09AM INF scanned ~0 bytes (0) in 1.13ms\n", "12:10AM INF scanned ~0 bytes (0) in 1.57s\n"},
		"jscpd":    {report, `"detectionDate": "2027-01-01T00:09:10.079Z",`, `"detectionDate": "2027-01-01T00:09:05.105Z",`},
	} {
		open, held := of(c[0], c[1]), of(c[0], c[2])
		if got := unlike(tool, open, held); len(got) != 0 {
			t.Fatalf("%s: %q", tool, got)
		}
		if len(unlike("eslint", open, held)) == 0 {
			t.Fatalf("%s: another tool's times are left out too", tool)
		}
		if len(unlike(tool, of(c[0], c[1]+"12 leaks in 3ms"), held)) == 0 {
			t.Fatalf("%s: more than the time is left out", tool)
		}
	}
}

func TestOpenEveryPlaceOfADifferenceIsShown(t *testing.T) {
	got := places([]byte("a1 b c d1 e"), []byte("a2 b c d2 e"))
	if !strings.Contains(got, "at byte 0:") || !strings.Contains(got, "at byte 7:") {
		t.Fatal(got)
	}
	var a, b strings.Builder
	for i := range shown + 3 {
		fmt.Fprintf(&a, "x%d same ", i)
		fmt.Fprintf(&b, "y%d same ", i)
	}
	if got := places([]byte(a.String()), []byte(b.String())); !strings.HasSuffix(got, "and 3 more places") {
		t.Fatal(got)
	}
}

func TestOpenTheRunFolderIsAsLongAsGragasOne(t *testing.T) {
	cache := testkit.TempDir(t)
	folder, done, err := runFolder(cache)
	if err != nil {
		t.Fatal(err)
	}
	of := filepath.Join(cache, "scratch", filepath.Base(folder))
	if len(folder) != len(of) || !strings.HasPrefix(filepath.Base(folder), "box-") {
		t.Fatal(folder)
	}
	if err := done(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenARefusalOnBothSidesIsNotRed(t *testing.T) {
	held := side{Response: []byte(`{"ok":{"ran":false,"why":"no"}}`)}
	if got := judgeByTheJob("findings", held, nil, 1, nil); got != refusedBoth {
		t.Fatal(got)
	}
	if got := judgeByTheJob("findings", held, []string{"stdout differs"}, 1, nil); got == refusedBoth {
		t.Fatal(got)
	}
	if got := judge("findings", side{}, side{Failed: "no node_modules"}); got != "cannot answer behind the block: no node_modules" {
		t.Fatal(got)
	}
}

// go has no record.json, so its one call is the job's own, with every file it needs.
func TestOpenGoHasAFindingsCallOfItsOwn(t *testing.T) {
	calls, err := probes("", plan{Name: "go"})
	if err != nil || len(calls) != 1 || calls[0].call.Op != "findings" {
		t.Fatalf("%v, %v", calls, err)
	}
	for _, name := range append(calls[0].call.Fixtures, "tools/go.mod", ".gragas/presets/go/go-analyzers.json") {
		if calls[0].files[name] == "" {
			t.Fatalf("no %s", name)
		}
	}
	work := testkit.TempDir(t)
	err = withCall(work, work, plan{}, calls[0], func() error {
		_, err := os.ReadFile(filepath.Join(work, "tools", "go.mod"))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
