package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestTheRunNamesItsOwnConfigAndEveryFile(t *testing.T) {
	t.Parallel()
	got, err := Jscpd{}.Plan(wire.PlanRequest{Target: "source", Fixtures: []string{"a.ts", "b.ts"}})
	if err != nil {
		t.Fatal(err)
	}
	argv := got.Steps[0].Run.Argv
	if argv[0] != "--config" || argv[1] != "{scratch}/"+ownConfig {
		t.Errorf("argv starts %q", argv[:2])
	}
	if want := []string{"{scratch}/a.ts", "{scratch}/b.ts"}; !slices.Equal(argv[len(argv)-2:], want) {
		t.Errorf("argv ends %q, want %q", argv[len(argv)-2:], want)
	}
}

func TestACloneIsAFindingAndAnythingElseDidNotRun(t *testing.T) {
	t.Parallel()
	clone := `{"statistics":{},"duplicates":[{"firstFile":{"name":"/s/a.ts","start":1,"end":12},"secondFile":{"name":"/s/b.ts","start":3,"end":14}}]}`
	zero, one := 0, 1
	ask := func(exit *int, report string) wire.FindingsResponse {
		t.Helper()
		run := wire.Result{Kind: wire.KindRun, Exit: exit}
		if report != "" {
			run.Files = []wire.File{{Path: reportFile, Data: wire.Bytes{Data: []byte(report)}}}
		}
		req := wire.FindingsRequest{Fixtures: []string{"a.ts", "b.ts"}}
		req.Scratch, req.Have = "/s", []wire.Result{run}
		got, err := Jscpd{}.Findings(req)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := ask(&zero, clone); !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "a.ts" || got.Findings[0].Line != 1 {
		t.Errorf("a clone: %+v", got)
	}
	if got := ask(&zero, `{"statistics":{},"duplicates":[]}`); !got.Ran || len(got.Findings) != 0 {
		t.Errorf("no clone: %+v", got)
	}
	for name, got := range map[string]wire.FindingsResponse{
		"exit 1":           ask(&one, clone),
		"no report":        ask(&zero, ""),
		"another file":     ask(&zero, `{"statistics":{},"duplicates":[{"firstFile":{"name":"/s/c.ts"},"secondFile":{"name":"/s/a.ts"}}]}`),
		"another JSON":     ask(&zero, `{}`),
		"a cut-off report": ask(&zero, `{"statistics":`),
	} {
		if got.Ran {
			t.Errorf("%s ran", name)
		}
	}
}

func TestThePresetTakesNoNumber(t *testing.T) {
	t.Parallel()
	e := wire.PresetEntry{Key: entry, Target: "source"}
	got, err := Jscpd{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}})
	if err != nil || len(got.Files) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	e.Value = wire.Value("5")
	if _, err := (Jscpd{}).Preset(wire.PresetRequest{Entries: []wire.PresetEntry{e}}); err == nil {
		t.Error("a value was taken")
	}
}
