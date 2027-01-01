package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// manifest is the bundle's plugin.json, read as JSON: what the manifest says is held by value, never by its spelling.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestAstGrepAnswers holds what the manifest answers for ast-grep: it is delivered by "place", rules.yml is the one placed
// file, the setting names it at the project's ruleDirs, it compares and merges nothing, and the install
// is the tool's own, at the one release, and the run line scans the project. It extends too: the rules are read from the installed package where there is
// one, through rule files the plugin is given as rules.yml, and no config is code.
// Risk: a bundle that places a file preset does not write, or whose rules gragas reads behind the sandbox.
func TestAstGrepAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"delivery":          "place",
		"extends":           true,
		"config_loads_code": false,
		"resolve_from":      "node_modules",
		"place":             []any{"rules.yml"},
		"setting":           map[string]any{"file": "rules.yml", "at": "/ruleDirs", "form": "list"},
		"merge":             nil,
		"provides":          []any{"plan", "entries", "findings", "build", "compare", "report", "comments"},
		"wiring":            map[string]any{"run_line": "node_modules/.bin/ast-grep scan --no-ignore hidden", "run_line_shown": "node_modules/.bin/ast-grep scan --no-ignore hidden --rule {shown}", "install": []any{"npm", "install", "--save-dev", "--save-exact", "@ast-grep/cli@0.51.0"}},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], w)
		}
	}
}

// TestBuildGolden holds testdata/golden/build.golden to the file the build case answers: the golden is the text a
// person reads, so it moves only with the case.
func TestBuildGolden(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "8-build", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r struct {
		Ok struct {
			Files []struct{ Path, Text string } `json:"files"`
		} `json:"ok"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || len(r.Ok.Files) == 0 {
		t.Fatalf("the build case does not answer one file: %v", err)
	}
	golden, err := os.ReadFile(filepath.Join(bundle, "testdata", "golden", "build.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if string(golden) != r.Ok.Files[0].Text {
		t.Errorf("build.golden is not the text the build case answers:\n%s\nwant\n%s", golden, r.Ok.Files[0].Text)
	}
}
