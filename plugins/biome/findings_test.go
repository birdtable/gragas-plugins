package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// answered reads one run's output as the engine hands it in, of a run over x/a.ts and x/b.ts.
func answered(t *testing.T, exit int, stdout string) wire.FindingsResponse {
	t.Helper()
	got, err := Biome{}.Findings(wire.FindingsRequest{Fixtures: []string{"x/a.ts", "x/b.ts"}, Gathered: wire.Gathered{
		Scratch: "/s", Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func one(category, severity, file string) string {
	return fmt.Sprintf(`{"category":%q,"severity":%q,"message":"m","location":{"path":%q,"start":{"line":1,"column":17}}}`, category, severity, file)
}

func reported(skipped int, diagnostics ...string) string {
	return fmt.Sprintf(`{"summary":{"skipped":%d},"diagnostics":[%s]}`, skipped, strings.Join(diagnostics, ","))
}

const found = "lint/complexity/noExcessiveCognitiveComplexity"

func TestFindingsAreARulesByGroupAndName(t *testing.T) {
	got := answered(t, 1, reported(0, one(found, "error", "/s/x/b.ts"), one(found, "info", "x/a.ts"), one("suppressions/unused", "warning", "x/b.ts")))
	want(t, fmt.Sprint(got.Ran, got.Findings), "true [{complexity/noExcessiveCognitiveComplexity m x/a.ts 1 17 info }"+
		" {complexity/noExcessiveCognitiveComplexity m x/b.ts 1 17 error } {suppressions/unused m x/b.ts 1 17 warning }]")
	if got := answered(t, 0, reported(0)); !got.Ran || len(got.Findings) != 0 {
		t.Errorf("a clean run: %v", got)
	}
}

func TestWhatIsNoLintRunDidNotRun(t *testing.T) {
	finding := one(found, "error", "x/a.ts")
	for name, c := range map[string]struct {
		exit   int
		stdout string
	}{
		"no report":                   {1, ""},
		"no summary":                  {0, `{"diagnostics":[]}`},
		"no diagnostics":              {0, `{"summary":{"skipped":0}}`},
		"a file skipped, exit 0":      {0, reported(1)},
		"a file not read":             {0, reported(0, one("fs/io", "error", "x/a.ts"))},
		"a file that does not parse":  {1, reported(0, finding, one("parse", "error", "x/b.ts"))},
		"a file over the size":        {1, reported(0, one("lint", "warning", "x/a.ts"))},
		"no file":                     {1, reported(0)},
		"another exit":                {2, reported(0, finding)},
		"a file the run did not name": {1, reported(0, one(found, "error", "x/c.ts"))},
		"a level that is none":        {1, reported(0, one(found, "loud", "x/a.ts"))},
	} {
		if got := answered(t, c.exit, c.stdout); got.Ran || got.Why == "" || len(got.Findings) != 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}
