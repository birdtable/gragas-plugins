package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func builtOf(t *testing.T, stands string, packages ...packageEntries) string {
	t.Helper()
	got, err := buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", StandsAt: stands, Packages: packages})
	if err != nil {
		t.Fatal(err)
	}
	return got.Files[0].Text
}

// TestTheBuiltFileLeavesPlacedAndConfigFilesAlone: gragas's placed files are ignored, and the rule against a default
// export is off in ESLint's own config file, at the root and in each package's folder, and nowhere else.
func TestTheBuiltFileLeavesPlacedAndConfigFilesAlone(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	off := `"rules": {` + "\n      " + `"import-x/no-default-export": "off"`
	text := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}}, packageEntries{Folder: "apps/[web]", Entries: []packageEntry{modules}})
	for _, want := range []string{
		"export default [\n  {\n    \"ignores\": [\n      \".gragas/presets/**\"\n    ]\n  },",
		"\"files\": [\n      \"apps/\\\\[web\\\\]/eslint.config.{js,mjs,cjs,ts,mts,cts}\",\n      \"eslint.config.{js,mjs,cjs,ts,mts,cts}\"\n    ],\n    " + off,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("want %s in:\n%s", want, text)
		}
	}
	below := builtOf(t, "apps", packageEntries{Folder: "apps/web", Entries: []packageEntry{modules}})
	if strings.Contains(below, ".gragas") || !strings.Contains(below, "\"files\": [\n      \"eslint.config.{js,mjs,cjs,ts,mts,cts}\",\n      \"web/eslint.config.{js,mjs,cjs,ts,mts,cts}\"\n    ]") {
		t.Errorf("a config below the root:\n%s", below)
	}
	other := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars"})}})
	if strings.Contains(other, "eslint.config") || !strings.Contains(other, ".gragas/presets/**") {
		t.Errorf("a build without the rule:\n%s", other)
	}
	if empty := builtOf(t, ""); strings.Contains(empty, ".gragas") {
		t.Errorf("a build of nothing:\n%s", empty)
	}
}

// TestAProjectThatTakesTheBuiltFileHasNoLooseningOfItsOwn: the read places no probe for what the build says of placed
// and config files and names no pattern of it, and a project that switches the rule off under src is still told.
func TestAProjectThatTakesTheBuiltFileHasNoLooseningOfItsOwn(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}}, packageEntries{Folder: "apps/web", Entries: []packageEntry{modules}})
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	read := func(own string) (entries []wire.Entry, probed []string) {
		config := []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte("import preset from \"" + builtTarget + "\";\n\nexport default [...preset" + own + "];\n")}}}
		var have []wire.Result
		for round := range rounds {
			plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range plan.Steps {
				if s.Read != nil {
					have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}})
					continue
				}
				probe, zero := s.Run.Place[0].Path, 0
				probed = append(probed, probe)
				printed := `{"rules":{"` + defaultExportRule + `":[2]}}`
				if own != "" && strings.HasPrefix(probe, "src/") {
					printed = `{"rules":{"` + defaultExportRule + `":[0]}}`
				}
				// no config names a file of an ignored folder
				if strings.HasPrefix(probe, ".gragas/") {
					printed = "undefined"
				}
				have = append(have, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(printed)}})
			}
			if plan.Final {
				break
			}
		}
		out, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, Target: "source"})
		if err != nil {
			t.Fatal(err)
		}
		return out.Entries, probed
	}

	entries, probed := read("")
	if len(entries) != 1 || entries[0].Key != defaultExportRule || !entries[0].On || len(entries[0].Options) != 0 {
		t.Errorf("the built file alone: %+v", entries)
	}
	for _, probe := range probed {
		if strings.HasPrefix(probe, ".gragas/") {
			t.Errorf("a probe in gragas's folder: %s", probe)
		}
	}

	entries, _ = read(`, { files: ["src/**"], rules: { "import-x/no-default-export": "off" } }`)
	if len(entries) != 1 || string(entries[0].Options) != `{"scope.notFor":["src/"]}` {
		t.Errorf("switched off under src: %+v", entries)
	}
}
