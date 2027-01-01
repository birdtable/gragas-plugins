package main

import (
	"bytes"
	"encoding/json"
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
	if _, red := judgeByTheJob(callOf("findings"), side{}, diffs, 1, nil); !red {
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
	if got, red := judgeByTheJob(callOf("entries"), side{}, nil, 0, err); err == nil || !red || !strings.HasPrefix(got, "not compared") {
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

func TestOpenAStepsArgvIsFilled(t *testing.T) {
	argv := []string{"--config", "{scratch}/.gitleaks.toml", "{null}"}
	want := []string{"--config", "f/.gitleaks.toml", os.DevNull}
	if got := filled(argv, "f"); !slices.Equal(got, want) {
		t.Fatalf("%q", got)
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
	if got, red := judgeByTheJob(callOf("entries"), side{}, diffs, compared, err); got != noTool || red {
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

// The recorded stderr of gitleaks at another minute is the same, with its coloured and its DBG lines, and a
// line that loses its colour still shows.
func TestOpenARecordedGitleaksRunAtAnotherMinuteIsTheSame(t *testing.T) {
	recorded, err := filepath.Glob("../../plugins/gitleaks/6.0.0/testdata/recordings/8.30.1/*.stderr")
	if err != nil || len(recorded) == 0 {
		t.Fatalf("%v, %v", recorded, err)
	}
	of := func(text []byte) result {
		r := ran(0, "")
		r.Stderr = (*blob)(&text)
		return r
	}
	for _, name := range recorded {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		later := bytes.ReplaceAll(b, []byte("9:40AM"), []byte("12:05PM"))
		if bytes.Equal(b, later) {
			t.Fatalf("%s: no time to move", name)
		}
		if got := unlike("gitleaks", of(b), of(later)); len(got) != 0 {
			t.Fatalf("%s: %q", name, got)
		}
		if got := unlike("gitleaks", of(b), of(bytes.Replace(later, []byte("\x1b[90m"), nil, 1))); len(got) == 0 {
			t.Fatalf("%s: a difference in colour does not show", name)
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

// callOf is a recorded call of op.
func callOf(op string) probe { return probe{call: call{Op: op}, recorded: true} }

// A refusal on both sides is green for a recorded call, and red for a call of the job's own, which is there
// to show an answer. The row gives the plugin's reason either way.
func TestOpenARefusalOnBothSidesIsRedForTheJobsOwnCall(t *testing.T) {
	held := side{Response: []byte(`{"ok":{"ran":false,"why":"no config"}}`)}
	own := probe{call: call{Op: "findings"}}
	for _, c := range []probe{callOf("findings"), own} {
		got, red := judgeByTheJob(c, held, nil, 1, nil)
		if got != refusedBoth+": no config" || red != !c.recorded {
			t.Fatalf("recorded %t: %q, red %t", c.recorded, got, red)
		}
	}
	if got, red := judgeByTheJob(callOf("findings"), held, []string{"stdout differs"}, 1, nil); !red || got != "stdout differs" {
		t.Fatal(got)
	}
	if got := judge("findings", side{}, side{Failed: "no node_modules"}); got != "cannot answer behind the block: no node_modules" {
		t.Fatal(got)
	}
}

// "no tool runs" is green for a recorded call, and red for a call of the job's own, with the plugin's why.
func TestOpenNoToolRunsIsRedForTheJobsOwnCall(t *testing.T) {
	held := side{Response: []byte(`{"ok":{"ran":false,"why":"no config"}}`)}
	for _, c := range []probe{callOf("findings"), {call: call{Op: "findings"}}} {
		got, red := judgeByTheJob(c, held, nil, 0, nil)
		if got != noTool+": no config" || red != !c.recorded {
			t.Fatalf("recorded %t: %q, red %t", c.recorded, got, red)
		}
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
	// gragas gathers a plugin's reads from the fixtures it is given, so each file the plan reads is one.
	for name := range calls[0].files {
		if !slices.Contains(calls[0].call.Fixtures, name) {
			t.Errorf("%s is laid and is no fixture, so no read of the plan finds it", name)
		}
	}
	// The plugin reads its preset strictly and refuses one with no flags key, so the file laid here is read so too.
	var preset struct {
		Build any
		On    []string
		Flags map[string]any
	}
	dec := json.NewDecoder(strings.NewReader(calls[0].files[".gragas/presets/go/go-analyzers.json"]))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&preset); err != nil || len(preset.On) == 0 || preset.Flags == nil {
		t.Errorf("go-analyzers.json is not one the plugin takes: %v, on %q, flags %v", err, preset.On, preset.Flags)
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

// A recorded call that showed no difference and has no finding is not red; a call of the job's own is there
// to show an answer, and is.
func TestOpenNoFindingOnEitherSideIsRedForTheJobsOwnCallAlone(t *testing.T) {
	none := side{Response: []byte(`{"ok":{"ran":true,"findings":[]}}`)}
	without := none
	without.Unblocked = true
	own := probe{call: call{Op: "findings"}}
	for _, c := range []probe{callOf("findings"), own} {
		for by, judged := range map[string]func() (string, bool){
			"the job": func() (string, bool) { return judgeByTheJob(c, none, nil, 1, nil) },
			"gragas":  func() (string, bool) { return judgeByGragas(c, without, none) },
		} {
			got, red := judged()
			if red != !c.recorded || c.recorded && got != "same, no finding on either side" {
				t.Fatalf("%s, recorded %t: %q, red %t", by, c.recorded, got, red)
			}
		}
	}
	refused := side{Response: []byte(`{"error":{"code":"input"}}`)}
	if got, red := judgeByTheJob(callOf("findings"), refused, nil, 1, nil); !red {
		t.Fatalf("an error on both sides: %q", got)
	}
}

// A recorded call that names no config runs without the block on both sides, which is not red. One that
// names a config is held to the block.
func TestOpenACallWithNoConfigMayRunWithoutTheBlock(t *testing.T) {
	ran := side{Unblocked: true, Response: []byte(`{"ok":{}}`)}
	if got, red := judgeByGragas(callOf("entries"), ran, ran); red || got != "names no config, so it runs without the block: nothing is compared" {
		t.Fatalf("%q, red %t", got, red)
	}
	configured := callOf("findings")
	configured.call.Config = []string{"a.toml"}
	for _, c := range []probe{configured, {call: call{Op: "findings"}}} {
		if got, red := judgeByGragas(c, ran, ran); !red || !strings.HasPrefix(got, "the block was not reached") {
			t.Fatalf("recorded %t: %q, red %t", c.recorded, got, red)
		}
	}
	failed := side{Unblocked: true, Failed: "exit status 3"}
	if got, red := judgeByGragas(callOf("findings"), ran, failed); !red {
		t.Fatalf("a failed run: %q", got)
	}
}

// The osv-scanner plugin refuses an ignore with no reason.
func TestOpenTheIgnoreOfOsvScannerSaysWhy(t *testing.T) {
	calls, err := probes("", plan{Name: "osv-scanner"})
	if err != nil || len(calls) != 1 {
		t.Fatalf("%v, %v", calls, err)
	}
	if got := calls[0].files["osv-scanner.toml"]; !strings.Contains(got, "\nreason = \"") {
		t.Fatalf("%q", got)
	}
}

// gitleaks' recorded calls reach the block, so the job adds none.
func TestOpenGitleaksHasNoCallOfTheJobsOwn(t *testing.T) {
	if calls, err := probes("", plan{Name: "gitleaks"}); err != nil || len(calls) != 0 {
		t.Fatalf("%v, %v", calls, err)
	}
}
