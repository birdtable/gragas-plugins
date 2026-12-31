package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOfOneKindIsBuiltForThatKindsPackageAlone: from the one call gragas 2c40d2be77581e1605a01aa072f49a1f88f64933
// makes for a repository with a Go service and two TypeScript packages of different kinds, the rule that holds for a
// library alone (no-console) is on in the library and at the root, which has every kind, and not in the web app; the
// rule for all TypeScript (no-var) is on in both, and nothing is written for the service. The rules are made up.
func TestARuleOfOneKindIsBuiltForThatKindsPackageAlone(t *testing.T) {
	var req wire.BuildRequest
	recorded(t, "../gragas-2c40d2be/01-build.json", "build", &req)
	got, err := buildPlugin(t).Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].Path != builtPath || len(got.NotDone) != 0 {
		t.Fatalf("built = %+v, want %s alone and nothing not done", got, builtPath)
	}
	_, list, found := strings.Cut(got.Files[0].Text, "export default ")
	if !found {
		t.Fatalf("the built file exports nothing:\n%s", got.Files[0].Text)
	}
	list = strings.ReplaceAll(strings.TrimSuffix(strings.TrimSpace(list), ";"), "tseslint.parser", `"parser"`)
	type block struct {
		Files   []any          `json:"files"`
		Ignores []string       `json:"ignores"`
		Rules   map[string]any `json:"rules"`
	}
	var blocks, rules []block
	if err := json.Unmarshal([]byte(list), &blocks); err != nil {
		t.Fatalf("%v:\n%s", err, list)
	}
	for _, b := range blocks {
		if b.Rules != nil {
			rules = append(rules, b)
		}
	}
	const linted = "**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"
	on := []any{"error"}
	want := []block{
		{Files: []any{linted}, Ignores: []string{"apps/web/**", "packages/client/**", "services/api/**"}, Rules: map[string]any{"no-console": on, "no-var": on}},
		{Files: []any{[]any{"apps/web/**", linted}}, Rules: map[string]any{"no-var": on}},
		{Files: []any{[]any{"packages/client/**", linted}}, Rules: map[string]any{"no-console": on, "no-var": on}},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("the blocks with rules = %+v, want %+v", rules, want)
	}
}
