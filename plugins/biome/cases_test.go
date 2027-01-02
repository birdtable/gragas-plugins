package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

// TestCases holds testdata/cases to what this package answers, so gragas plugin test judges the same. The build case
// is what the test under _npm runs with the locked Biome.
func TestCases(t *testing.T) {
	plain := request(entry("20"))
	exempt := entry("20")
	exempt.Exempt = []string{"**/*.test.ts"}
	shaped := request(exempt)
	shaped.LeftOut = []wire.RuleLeftOut{{Rule: rule, Folders: []string{"examples"}}}
	var all []plugintest.Case
	for i, c := range []struct {
		op   wire.Op
		body any
	}{
		{"build", plain},
		{"build", shaped},
		{"comments", wire.CommentsRequest{ToolVersion: "2.6.12", Files: []wire.File{file("a.ts", "// biome-ignore lint: why\nf()\n")}}},
		{"plan", wire.PlanRequest{Target: target, For: wire.ForRun, Fixtures: []string{"a.ts"}, Gathered: wire.Gathered{ToolVersion: "2.6.12", Config: placed(t, plain), Have: []wire.Result{}}}},
		{"entries", wire.EntriesRequest{Target: target, Gathered: wire.Gathered{ToolVersion: "2.6.12", Config: placed(t, plain), Have: []wire.Result{}}}},
	} {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, c.op), Op: c.op, Body: c.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}

// TestManifestAnswers holds what the manifest answers to what the code does.
func TestManifestAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for member, want := range map[string]any{
		"tool_versions": toolVersions,
		"targets":       []any{target},
		"delivery":      "place",
		"place":         []any{scriptName, configName},
		"build":         map[string]any{"own": "project.json", "names": []any{scriptName, configName, shownName}, "inputs": []any{}, "mark": false},
	} {
		if !reflect.DeepEqual(m[member], want) {
			t.Errorf("plugin.json %s is %v, want %v", member, m[member], want)
		}
	}
}
