package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func placedConfig(text string) []wire.Config {
	return []wire.Config{{Path: "eslint.config.js", Data: &wire.Bytes{Data: []byte(text)}}}
}

// TestTheBuiltFileReadAsTheConfigProbesNoPlacedFolder: its own ignore of the placed files asks for no print.
func TestTheBuiltFileReadAsTheConfigProbesNoPlacedFolder(t *testing.T) {
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars"})}})
	if !strings.Contains(built, placedFiles) {
		t.Fatalf("the built file has no ignore of its own:\n%s", built)
	}
	if got := probed(placedConfig(built)); len(got) != len(probes) {
		t.Errorf("probed %q", got)
	}
	p := `{"rules":{"no-var":[2]}}`
	out := readOf(t, built, slices.Repeat([]string{p}, len(probes))...)
	if !strings.Contains(out, `"key":"no-var"`) || strings.Contains(out, "notFor") {
		t.Errorf("got %s", out)
	}
}

// TestTheReadStillProbesThePlacedPatternElsewhere: only the ignore as build writes it is passed over.
func TestTheReadStillProbesThePlacedPatternElsewhere(t *testing.T) {
	const placed = ".gragas/presets/"
	for config, want := range map[string][]string{
		`export default [{ files: [".gragas/presets/**"] }];`:                                 {placed},
		`export default [{ files: ["src/**"], ignores: [".gragas/presets/**"] }];`:            {placed, "src/"},
		`export default [{ "ignores": [".gragas/presets/**"], "files": ["src/**"] }];`:        {placed, "src/"},
		`export default [{ files, ignores: [".gragas/presets/**"] }];`:                        {placed},
		`export default [globalIgnores([".gragas/presets/**"])];`:                             {placed},
		`export default [{ ignores: ["!.gragas/presets/**"] }];`:                              {placed},
		`export default [{ ignores: [".gragas/presets/*"] }];`:                                {placed},
		`export default [{ ignores: [".gragas/presets/**"] }, { ignores: ["legacy/**"] }];`:   {"legacy/"},
		`export default [{ ignores: [".gragas/presets/**", "legacy/**"] }];`:                  {"legacy/"},
		`export default [{ files: ["src/**"] }, { ignores: [".gragas/presets/**"] }];`:        {"src/"},
		`export default [{ ignores: ["**/vendor/**", "**/.venv/**"] }];`:                      nil,
		`export default [{ files: ["**/vendor/**"] }];`:                                       {"vendor/"},
		`export default [{ files: ["src/**"], ignores: ["**/.venv/**"] }];`:                   {".venv/", "src/"},
		`export default [{ ignores: [".gragas/presets/**"], rules: { "no-var": "error" } }];`: nil,
	} {
		if got := folders(placedConfig(config)); !slices.Equal(got, want) {
			t.Errorf("%s: folders = %q, want %q", config, got, want)
		}
	}
}

// TestCompareNamesALooseningBesideThePlacedIgnore: the ignore changes nothing compare says of another folder.
func TestCompareNamesALooseningBesideThePlacedIgnore(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	exit := 0
	print := func(severity string) []wire.Result {
		return []wire.Result{{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{},
			Stdout: &wire.Bytes{Data: []byte(`{"rules":{"no-console":[` + severity + `]}}`)}}}
	}
	packages := []packageEntries{{Folder: "", Entries: []packageEntry{{PresetEntry: wire.PresetEntry{
		Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}}}}}
	said := func(config string) string {
		got := e.compare(compareRequest{
			ToolVersion: "10.16.0", Config: placedConfig(config), Packages: packages,
			Printed: map[string][]wire.Result{"": print("2"), "src/dev": print("0")},
			Placed:  map[string][]wire.Result{"": print("2")},
		})
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	alone := said(`export default [{ files: ["src/dev/**"] }];`)
	beside := said(`export default [{ ignores: [".gragas/presets/**"] }, { files: ["src/dev/**"] }];`)
	if !strings.Contains(alone, "src/dev") {
		t.Fatalf("the looser folder is not named: %s", alone)
	}
	if beside != alone {
		t.Errorf("beside our ignore compare says\n%s\nwant\n%s", beside, alone)
	}
}

// TestTheReadNamesALooseningBesideThePlacedIgnore: entries, the road check takes, still names the folder that is looser.
func TestTheReadNamesALooseningBesideThePlacedIgnore(t *testing.T) {
	root, in := `{"rules":{"no-var":[2]}}`, `{"rules":{"no-var":[0]}}`
	out := readOf(t, `export default [{ ignores: [".gragas/presets/**"] }, { files: ["src/dev/**"] }];`, root, root, in, in)
	if !strings.Contains(out, `"scope.notFor":["src/dev/"]`) {
		t.Errorf("got %s", out)
	}
}

// TestThePlacedPatternRepeatedIsNoFolderOfTheProjects: gragas's placed files are ignored by the built file itself, so a
// config that says so again, in globalIgnores or beside a files key, ignores no folder of the project's. Risk: each rule
// gets an exception for .gragas/presets, whose files git tracks, and check fails on every one.
func TestThePlacedPatternRepeatedIsNoFolderOfTheProjects(t *testing.T) {
	root, none := `{"rules":{"no-var":[2]}}`, "undefined"
	for config, folder := range map[string]int{
		`export default [globalIgnores([".gragas/presets/**"])];`:                       1,
		`export default [{ files: ["src/**"], ignores: [".gragas/presets/**"] }];`:      2,
		`export default [{ ignores: ["!.gragas/presets/**"] }, { files: ["src/**"] }];`: 2,
	} {
		have := []string{root, root, none, none}
		if folder == 2 {
			have = append(have, root, root)
		}
		out := readOf(t, config, have...)
		if !strings.Contains(out, `"key":"no-var"`) || strings.Contains(out, `"files":[`) || strings.Contains(out, "scope.notFor") {
			t.Errorf("%s: %s", config, out)
		}
	}
}
