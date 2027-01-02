package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnOlderKnipIsGivenWhatItKnows: below 6.45.0 knip has no subpaths, and a key it does not know fails its whole
// run. So the built file leaves the type out, the rule that asks for it is named as not held, and entries do not say
// it is on.
func TestAnOlderKnipIsGivenWhatItKnows(t *testing.T) {
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	}
	pkgs := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry("files", "r"), entry("subpaths", "s")}}}
	for version, has := range map[string]bool{"6.44.1": false, "6.44.2": false, "6.45.0": true, "6.56.0": true} {
		out, err := Knip{}.Build(wire.BuildRequest{ToolVersion: version, VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: pkgs,
			Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/knip"})
		if err != nil {
			t.Fatal(err)
		}
		text := out.Files[0].Text
		if strings.Contains(text, `"subpaths"`) != has {
			t.Errorf("%s: the built file is %s", version, text)
		}
		named := slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.Rule == "s" && n.What == "version" })
		if named == has {
			t.Errorf("%s: not done: %+v", version, out.NotDone)
		}
		got, err := Knip{}.Compare(wire.CompareRequest{ToolVersion: version, Packages: pkgs, Own: []wire.File{}, Results: []wire.Result{},
			Built: []wire.File{{Path: ".gragas/presets/knip/knip.json", Data: wire.Bytes{Data: []byte(text)}}}})
		if err != nil {
			t.Fatal(err)
		}
		missing := slices.ContainsFunc(got.Missing, func(m wire.MissingRule) bool { return m.Rule == "s" })
		if missing == has {
			t.Errorf("%s: missing: %+v", version, got.Missing)
		}
		if (settings{}).reported(version)["subpaths"] != has {
			t.Errorf("%s: reported by a config that says nothing: %v", version, !has)
		}
	}
}

// TestNoSuppressionsIsSaidWhereKnipHasThem: the flag is there from 6.55.0, and an older knip ends its run on it.
func TestNoSuppressionsIsSaidWhereKnipHasThem(t *testing.T) {
	for version, said := range map[string]bool{"6.44.1": false, "6.54.0": false, "6.55.0": true, "6.56.0": true} {
		got, err := Knip{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: version, Scratch: "/scratch", Config: []wire.Config{}, Have: []wire.Result{}},
			For: wire.ForRun, Target: "source", Fixtures: []string{"src/index.ts"}})
		if err != nil {
			t.Fatal(err)
		}
		if argv := got.Steps[0].Run.Argv; slices.Contains(argv, "--no-suppressions") != said {
			t.Errorf("%s: the run is %q", version, argv)
		}
	}
}
