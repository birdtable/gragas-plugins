package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configRead is a plan of the config read of text, at round, with what the reads so far gave.
func configRead(t *testing.T, text string, round int, have ...wire.Result) (wire.PlanResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Plan(wire.PlanRequest{
		For: wire.ForConfig,
		Gathered: wire.Gathered{
			ToolVersion: "6.0.3",
			Config:      []wire.Config{cfg("tsconfig.json", text)}, Have: have,
		},
		Target: "source", Round: round,
	})
}

// given is the result of a read step that found the file at path.
func given(round, step int, path, text string) wire.Result {
	return wire.Result{Round: round, Step: step, Kind: wire.KindRead, Files: []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}}
}

// globs are what the read steps of a plan ask for; a run step is a failure.
func globs(t *testing.T, resp wire.PlanResponse) []string {
	t.Helper()
	var out []string
	for _, s := range resp.Steps {
		if s.Read == nil {
			t.Fatalf("got a step that is no read: %+v", s)
		}
		out = append(out, s.Read.Glob)
	}
	return out
}

func runs(resp wire.PlanResponse) bool {
	return resp.Final && len(resp.Steps) == 1 && resp.Steps[0].Run != nil
}

func TestAnExtendsOfASiblingIsReadThenRun(t *testing.T) {
	text := `{"extends":"./tsconfig.base.json"}`
	first, err := configRead(t, text, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, first); first.Final || !slices.Equal(got, []string{"tsconfig.base.json"}) {
		t.Fatalf("round 0 reads %v, final %v", got, first.Final)
	}
	second, err := configRead(t, text, 1, given(0, 0, "tsconfig.base.json", `{"compilerOptions":{"strict":true}}`))
	if err != nil || !runs(second) {
		t.Fatalf("round 1: %+v, %v; want the run", second, err)
	}
}

func TestAChainOfTwoBasesIsReadInTwoRounds(t *testing.T) {
	text := `{"extends":"./configs/base"}`
	first, err := configRead(t, text, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, first); !slices.Equal(got, []string{"configs/base", "configs/base.json"}) {
		t.Fatalf("round 0 reads %v", got)
	}
	base := given(0, 1, "configs/base.json", `{"extends":"./strict.json"}`)
	second, err := configRead(t, text, 1, base)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, second); !slices.Equal(got, []string{"configs/strict.json"}) {
		t.Fatalf("round 1 reads %v", got)
	}
	third, err := configRead(t, text, 2, base, given(1, 0, "configs/strict.json", `{}`))
	if err != nil || !runs(third) {
		t.Fatalf("round 2: %+v, %v; want the run", third, err)
	}
}

func TestABaseThatIsNotGivenIsRefused(t *testing.T) {
	_, err := configRead(t, `{"extends":"./base.json"}`, 1)
	if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, `"base.json"`) || !strings.Contains(msg, "tracked") {
		t.Fatalf("refused as %q", msg)
	}
}

func TestABaseIsHeldToTheRefusalsOfTheConfig(t *testing.T) {
	for name, base := range map[string]string{
		"references":      `{"references":[{"path":"../b"}]}`,
		"compiler plugin": `{"compilerOptions":{"plugins":[{"name":"x"}]}}`,
		"above":           `{"extends":"../base.json"}`,
	} {
		_, err := configRead(t, `{"extends":"./base.json"}`, 1, given(0, 0, "base.json", base))
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "base.json") {
			t.Errorf("%s: refused as %q", name, msg)
		}
	}
}

func TestAnExtendsAboveTheFolderOrAGlobIsRefused(t *testing.T) {
	for _, to := range []string{"../base.json", "./a/../../base.json", "/base.json", "./*.json", "./{a,b}.json"} {
		_, err := configRead(t, `{"extends":"`+to+`"}`, 0)
		refusal(t, err, "/config/0/data/text")
	}
}
