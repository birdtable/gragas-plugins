package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARunOfTheBuiltFileRunsItWhereAProjectHasIt: a proof hands the built file over at the top of the scratch folder,
// so the run places it in .gragas/presets/eslint and names it there. A project's own config is named as it is. Risk: no
// zone matches a file of an example, and a bad example passes.
func TestARunOfTheBuiltFileRunsItWhereAProjectHasIt(t *testing.T) {
	out, err := buildFrom(t, []wire.PresetEntry{{Key: zonesRule, Target: "source", Severity: wire.SeverityError, Rules: []string{"layers"},
		Options: wire.Value(`{"zones":[{"target":["src/model/**"],"from":["src/core/**"]}]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	built := out.Files[0].Text
	const top, own = inScratch + builtPath, "export default [];\n"
	of := func(path, text string) wire.Config {
		return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
	}
	for name, c := range map[string]struct {
		config []wire.Config
		named  string
		placed bool
	}{
		"the built file":              {[]wire.Config{of(builtPath, built)}, "{scratch}/" + builtRead, true},
		"beside itself in its place":  {[]wire.Config{of(builtPath, built), of(builtRead, built)}, "{scratch}/" + builtRead, false},
		"a project's own":             {[]wire.Config{of(builtPath, own)}, top, false},
		"a project's with its preset": {[]wire.Config{of(builtPath, own), of(builtRead, built)}, top, false},
	} {
		plan, err := buildPlugin(t).Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: c.config},
			For: wire.ForRun, Target: "source", Fixtures: []string{"bad.js"}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		run := plan.Steps[0].Run
		at := slices.Index(run.Argv, "-c")
		if at < 0 || run.Argv[at+1] != c.named {
			t.Errorf("%s: the run is %q, want -c %s", name, run.Argv, c.named)
		}
		i := slices.IndexFunc(run.Place, func(f wire.File) bool { return f.Path == builtRead })
		if (i >= 0) != c.placed || i >= 0 && string(run.Place[i].Data.Raw()) != built {
			t.Errorf("%s: placed %+v, want the built file at %s: %v", name, run.Place, builtRead, c.placed)
		}
	}
	for name, config := range map[string][]wire.Config{
		"a changed built file":   {of(builtPath, built+"// mine\n")},
		"its paths, no checksum": {of(builtPath, "export default [{ basePath: import.meta.dirname + \"/../../..\" }];\n")},
		"another in its place":   {of(builtPath, built), of(builtRead, "export default [];\n")},
	} {
		_, err := buildPlugin(t).Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config},
			For: wire.ForRun, Target: "source", Fixtures: []string{"bad.js"}})
		if err == nil || !strings.Contains(err.Error(), "ESLint was not run") {
			t.Errorf("%s: %v, want a refusal", name, err)
		}
	}
}

// TestARunPlacesAPackageJSONWhereNobodyBroughtOne: a run of a config that names the rule on undeclared dependencies
// gets a package.json, unless the config set or the files of the run hold one; a run without the rule and a print get
// none. Risk: an example of one file a side is judged by no package.json, or a step places a file over an example's own.
func TestARunPlacesAPackageJSONWhereNobodyBroughtOne(t *testing.T) {
	of := func(path, text string) wire.Config {
		return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
	}
	named := of(builtPath, "export default [{ rules: { \"import-x/no-extraneous-dependencies\": 2 } }];\n")
	for name, c := range map[string]struct {
		config   []wire.Config
		fixtures []string
		kind     wire.For
		placed   bool
	}{
		"the rule":                {[]wire.Config{named}, []string{"a.js"}, wire.ForRun, true},
		"without the rule":        {[]wire.Config{of(builtPath, "export default [];\n")}, []string{"a.js"}, wire.ForRun, false},
		"one in the config set":   {[]wire.Config{named, of("package.json", "{}")}, []string{"a.js"}, wire.ForRun, false},
		"one among the run files": {[]wire.Config{named}, []string{"a.js", "packages/a/package.json"}, wire.ForRun, false},
		"a print":                 {[]wire.Config{named}, []string{}, wire.ForConfig, false},
	} {
		plan, err := buildPlugin(t).Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: c.config},
			For: c.kind, Target: "source", Fixtures: c.fixtures})
		if err != nil || len(plan.Steps) == 0 {
			t.Fatalf("%s: %+v, %v", name, plan, err)
		}
		placed := false
		for _, s := range plan.Steps {
			if s.Run != nil {
				placed = placed || slices.ContainsFunc(s.Run.Place, func(f wire.File) bool {
					return f.Path == "package.json" && string(f.Data.Raw()) == packageJSON
				})
			}
		}
		if placed != c.placed {
			t.Errorf("%s: a package.json placed: %v, want %v", name, placed, c.placed)
		}
	}
}
