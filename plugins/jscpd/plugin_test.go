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

// TestTheProjectsOwnConfigIsNotTheBuiltOne: the built file is told by where it is placed, not by its name.
func TestTheProjectsOwnConfigIsNotTheBuiltOne(t *testing.T) {
	t.Parallel()
	got, err := readConfig([]wire.Config{
		{Path: ".jscpd.json", Data: &wire.Bytes{Data: []byte(`{"minTokens":80}`)}},
		{Path: ".config/jscpd.json", Data: &wire.Bytes{Data: []byte(`{"minTokens":90}`)}},
	})
	if err != nil || got.MinTokens != 80 {
		t.Errorf("%+v, %v", got, err)
	}
}

// TestCompareSaysAConfigThatIsNullOrGivesAKeyTwice: neither is passed over.
func TestCompareSaysAConfigThatIsNullOrGivesAKeyTwice(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		".jscpd.json":  `null`,
		"package.json": `{"jscpd":null}`,
		".config.json": `{"min-tokens":50,"minTokens":50}`,
	} {
		out, err := Jscpd{}.Compare(wire.CompareRequest{ToolVersion: "5.4.4", Own: []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(data)}}}})
		if err != nil || len(out.Unread) != 1 {
			t.Errorf("%s: %+v, %v", data, out, err)
		}
	}
}

// TestTheBuiltConfigUnderItsOwnName: a proof hands the built file over as jscpd.json, and a config of any other name is
// refused.
func TestTheBuiltConfigUnderItsOwnName(t *testing.T) {
	t.Parallel()
	handed := func(name string) []wire.Config {
		return []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(`{"minTokens":70,"minLines":7}`)}}}
	}
	if got, err := readConfig(handed("jscpd.json")); err != nil || got.MinTokens != 70 || got.MinLines != 7 {
		t.Errorf("jscpd.json: %+v, %v", got, err)
	}
	if got, err := readConfig(handed("other.json")); err == nil {
		t.Errorf("other.json: %+v, want a refusal", got)
	}
}

// A config that came with no bytes is never taken for no config.
func TestAConfigWithNoBytesIsRefused(t *testing.T) {
	t.Parallel()
	if got, err := readConfig([]wire.Config{{Path: ".jscpd.json"}}); err == nil {
		t.Errorf("read as %+v", got)
	}
}
