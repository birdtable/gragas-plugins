package main

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleOfOneKindIsBuiltForThatKindsPackageAlone: from the one call gragas 2c40d2be77581e1605a01aa072f49a1f88f64933
// makes for a repository with a Go service and two TypeScript packages of different kinds, the rule that holds for a
// library alone (forbidigo) is on in the library and at the root, which has every kind, and not in the service or the
// web app; the rule for all Go (errcheck) is on in the service and at the root alone. The rules are made up.
func TestARuleOfOneKindIsBuiltForThatKindsPackageAlone(t *testing.T) {
	t.Parallel()
	var req wire.BuildRequest
	recorded(t, "../gragas-2c40d2be/01-build.json", "build", &req)
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || len(got.NotDone) != 0 {
		t.Fatalf("built = %+v, want one file and nothing not done", got)
	}
	var built struct {
		Linters struct {
			Enable     []string `json:"enable"`
			Exclusions struct {
				Rules []struct {
					Linters []string `json:"linters"`
					Path    string   `json:"path"`
				} `json:"rules"`
			} `json:"exclusions"`
		} `json:"linters"`
	}
	if err := json.Unmarshal([]byte(got.Files[0].Text), &built); err != nil {
		t.Fatal(err)
	}
	want := map[string][]string{
		"main.go":                 {"errcheck", "forbidigo"},
		"services/api/main.go":    {"errcheck"},
		"packages/client/main.go": {"forbidigo"},
		"apps/web/main.go":        nil,
	}
	on := map[string][]string{}
	for file := range want {
		on[file] = nil
		for _, linter := range built.Linters.Enable {
			out := false
			for _, row := range built.Linters.Exclusions.Rules {
				if row.Path == "" {
					t.Fatalf("a row without a path: %+v", row)
				}
				out = out || slices.Contains(row.Linters, linter) && regexp.MustCompile(row.Path).MatchString(file)
			}
			if !out {
				on[file] = append(on[file], linter)
			}
		}
	}
	if !reflect.DeepEqual(on, want) {
		t.Errorf("the linters on for each file = %v, want %v:\n%s", on, want, got.Files[0].Text)
	}
}
