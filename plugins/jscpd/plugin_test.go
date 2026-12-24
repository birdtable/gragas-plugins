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

func TestThePresetTakesBothNumbersFromTheEntry(t *testing.T) {
	t.Parallel()
	ask := func(options string) (wire.PresetResponse, error) {
		return Jscpd{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{{Key: entry, Target: "source", Options: wire.Value(options)}}})
	}
	got, err := ask(`{"minLines":10,"minTokens":80}`)
	if err != nil || len(got.Files) != 1 || got.Files[0].Text != "{\n  \"minTokens\": 80,\n  \"minLines\": 10\n}\n" {
		t.Errorf("%+v, %v", got, err)
	}
	for _, bad := range []string{``, `{"minTokens":80}`, `{"minTokens":0,"minLines":10}`, `{"minTokens":80,"minLines":10,"mode":"weak"}`} {
		if _, err := ask(bad); err == nil {
			t.Errorf("options %q were taken", bad)
		}
	}
}

func TestAConfigThatNarrowsOrCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	file := func(name, data string) []wire.Config {
		return []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(data)}}}
	}
	got, err := readConfig(file(".jscpd.json", `{"minTokens":80}`))
	if err != nil || got != (thresholds{80, defaultLines}) {
		t.Errorf("%+v, %v", got, err)
	}
	for _, c := range [][]wire.Config{file(".jscpd.json", `{"ignore":["a"]}`), file(".jscpd.json", `[`), file("package.json", `{"jscpd":{"maxSize":"1kb"}}`)} {
		if _, err := readConfig(c); err == nil {
			t.Errorf("%s was read", c[0].Data.Data)
		}
	}
}
