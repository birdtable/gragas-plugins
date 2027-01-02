package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
	// Packages below the root, one of them in a folder whose name is a glob, and a rule left out for one folder beside
	// a root package with an exempt.
	apart := entry("20")
	apart.Exempt = []string{"gen/**"}
	narrow := entry("20")
	narrow.Files = []string{"lib/src/**"}
	placedBelow := request(apart)
	placedBelow.Packages = append(placedBelow.Packages,
		wire.BuildPackage{Folder: "app/[id]", Tags: []string{}, Entries: []wire.BuildEntry{entry("28")}},
		wire.BuildPackage{Folder: "lib", Tags: []string{}, Entries: []wire.BuildEntry{narrow}})
	placedBelow.LeftOut = []wire.RuleLeftOut{{Rule: rule, Folders: []string{"web"}}}
	second := entry("20")
	second.Files, second.Rules = []string{"web/src/**"}, []string{other}
	overlapped := request(entry("20"), second)
	overlapped.LeftOut = []wire.RuleLeftOut{{Rule: other, Folders: []string{"web"}}}
	// A glob that names a folder.
	folders := entry("20")
	folders.Files = []string{"src"}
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
		{"findings", wire.FindingsRequest{Fixtures: []string{"a.ts"}, Gathered: wire.Gathered{ToolVersion: "2.6.12", Scratch: "/s", Config: []wire.Config{}, Have: []wire.Result{{Kind: wire.KindRun, Exit: new(1), Stdout: &wire.Bytes{Data: []byte(reported(0, one(found, "error", "/s/a.ts")))}, Files: []wire.File{}}}}}},
		// A project with one line of its own, which holds src/a.ts to 21.
		{"build", owning(line("34", "21"), entry("20"))},
		{"build", placedBelow},
		{"build", overlapped},
		{"build", request(folders)},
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
	var globs []any
	for _, ending := range commented {
		globs = append(globs, "**/*"+ending)
		if !strings.Contains(everyFile, strings.TrimPrefix(ending, ".")) || !strings.Contains(script, "'"+ending[1:]+"'") {
			t.Errorf("%s is not linted by both the config and the script", ending)
		}
	}
	for member, want := range map[string]any{
		"comments":      map[string]any{"files": globs},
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
