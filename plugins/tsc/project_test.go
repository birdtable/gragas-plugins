package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestProjectDecisions is leaving out, of a package below the repository's root.
func TestProjectDecisions(t *testing.T) {
	entry := func(key, value string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: rules}}
	}
	packages := []wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{
		entry("noImplicitAny", "true", "any"),
		entry("skipLibCheck", "false", "libs"),
		entry("noUnusedLocals", "true", "unused", "dead"),
		entry("noImplicitReturns", "true", "returns"),
		entry("target", `"es2022"`, "target"),
	}}}
	left := []wire.RuleLeftOut{
		{Rule: "any"}, {Rule: "unused"}, {Rule: "libs", Folders: []string{"apps/web/src/gen"}}, {Rule: "target", Folders: []string{"apps"}},
	}
	kept, offs, missed := leaveOut(packages, left, left)
	var keys []string
	for _, k := range kept[0].Entries {
		keys = append(keys, k.Key)
	}
	if !slices.Equal(keys, []string{"skipLibCheck", "noUnusedLocals", "noImplicitReturns"}) {
		t.Errorf("kept = %q", keys)
	}
	if !slices.Equal(offs, []offOption{{Folder: "apps/web", Key: "noImplicitAny", Value: false}}) {
		t.Errorf("off options = %+v", offs)
	}
	// libs cannot be left out of a folder, unused stays for dead, and target has no value that turns it off.
	var not []string
	for _, n := range missed {
		not = append(not, n.Rule+" "+n.What)
	}
	if !slices.Equal(not, []string{"libs leave-out-folder", "unused leave-out-folder", "target leave-out"}) {
		t.Errorf("not_done = %q", not)
	}

	// Two entries of one option, one left out: it stays. So does a member that strict holds for another rule.
	left = []wire.RuleLeftOut{{Rule: "a"}, {Rule: "any"}}
	_, offs, missed = leaveOut([]wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{
		entry("noUnusedLocals", "true", "a"), entry("noUnusedLocals", "true", "b"),
		entry("strict", "true", "strict"), entry("noImplicitAny", "true", "any"),
	}}}, left, left)
	not = nil
	for _, n := range missed {
		not = append(not, n.Rule)
	}
	if len(offs) != 0 || !slices.Equal(not, []string{"a", "any"}) {
		t.Errorf("off options = %+v, not_done = %q", offs, not)
	}
}

// TestIsolatedModulesStaysUnderVerbatimModuleSyntax: TypeScript keeps isolatedModules on while verbatimModuleSyntax is,
// so it is not written false there.
func TestIsolatedModulesStaysUnderVerbatimModuleSyntax(t *testing.T) {
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Value: wire.Value("true"), Rules: []string{rule}}}
	}
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{entry("isolatedModules", "isolated"), entry("verbatimModuleSyntax", "verbatim")}}}
	one := []wire.RuleLeftOut{{Rule: "isolated"}}
	_, offs, missed := leaveOut(packages, one, one)
	if len(offs) != 0 || len(missed) != 1 || missed[0].Rule != "isolated" || missed[0].What != "leave-out-folder" {
		t.Errorf("one left out: off %+v, not_done %+v", offs, missed)
	}
	both := []wire.RuleLeftOut{{Rule: "isolated"}, {Rule: "verbatim"}}
	_, offs, missed = leaveOut(packages, both, both)
	want := []offOption{{Key: "isolatedModules"}, {Key: "verbatimModuleSyntax"}}
	if !slices.Equal(offs, want) || len(missed) != 0 {
		t.Errorf("both left out: off %+v, not_done %+v", offs, missed)
	}
}
