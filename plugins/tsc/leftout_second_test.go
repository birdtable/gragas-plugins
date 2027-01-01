package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleLeftOutIsNotInTheSecondFile: a rule left out of a whole package sets no option of the second file, at report
// or as a value that waits, and an option stays there for another rule. One left out in a folder below stays.
func TestARuleLeftOutIsNotInTheSecondFile(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, value string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: rules}, Files: []string{}, Exempt: []string{}}
	}
	entries := []wire.BuildEntry{
		entry("noImplicitReturns", "true", "returns"),
		entry("noUnusedParameters", "true", "params"),
		entry("noUnusedLocals", "true", "locals", "other"),
		entry("noImplicitOverride", "true", "below"),
		entry("paths", `{"a/*":["b/*"]}`, "paths"),
		entry("maxNodeModuleJsDepth", "1", "depth", "kept"),
	}
	level := []wire.RuleLevel{}
	for _, rule := range []string{"returns", "other", "below", "paths", "kept"} {
		level = append(level, wire.RuleLevel{Rule: rule, Level: wire.SetReport, Folders: []string{}})
	}
	got, err := p.Build(wire.BuildRequest{ToolVersion: "6.0.3", VersionFrom: wire.VersionManifest, Mark: "# m", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Folder: "web", Tags: []string{}, Entries: entries}}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{{Rule: "returns", Folders: []string{}}, {Rule: "params", Folders: []string{"web"}},
			{Rule: "locals", Folders: []string{}}, {Rule: "below", Folders: []string{"web/sub"}}, {Rule: "paths", Folders: []string{}},
			{Rule: "depth", Folders: []string{}}},
		Level:   level,
		Changed: []wire.RuleChange{},
		Shown: []wire.RuleChange{{Rule: "params", Key: "noUnusedParameters", Target: "source", Value: wire.Value("false")},
			{Rule: "depth", Key: "maxNodeModuleJsDepth", Target: "source", Value: wire.Value("5")}}})
	if err != nil {
		t.Fatal(err)
	}
	var shown []string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown = append(shown, f.Text)
		}
	}
	want := `-p "web/tsconfig.json" --maxNodeModuleJsDepth 1 --noImplicitOverride true --noUnusedLocals true --incremental false --composite false` + "\n"
	if !slices.Equal(shown, []string{want}) {
		t.Errorf("the second files are %q, want %q", shown, want)
	}
	for _, n := range got.NotDone {
		if n.What == "level-report" && slices.Contains([]string{"returns", "params", "locals", "paths"}, n.Rule) {
			t.Errorf("a rule left out is named as at report: %+v", n)
		}
	}
	// The rule left out below is run there all the same, so one row names the folder.
	var below [][]string
	for _, n := range got.NotDone {
		if n.Rule == "below" && n.What == "leave-out-folder" {
			below = append(below, n.Folders)
		}
	}
	if len(below) != 1 || !slices.Equal(below[0], []string{"web/sub"}) {
		t.Errorf("the rows of the rule left out below are of %v, want one of web/sub; not done %+v", below, got.NotDone)
	}
}
