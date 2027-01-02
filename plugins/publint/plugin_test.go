package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key string, level wire.Severity, rule string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: target, Severity: level, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
}

func conf(text string) []wire.Config {
	return []wire.Config{{Path: ".gragas/presets/publint/run.mjs", Data: &wire.Bytes{Data: []byte(text)}}}
}

// TestAnEditedScriptIsNotRead: what it sets is not known.
func TestAnEditedScriptIsNotRead(t *testing.T) {
	text := script(built{Rules: map[string]string{targetsKey: "error"}})
	for _, edited := range []string{
		strings.Replace(text, `const RULES = {"targets":"error"}`, `const RULES = {"targets":"off"}`, 1),
		strings.Replace(text, "const LEFT_OUT = []", `const LEFT_OUT = ["a"]`, 1),
		text + "process.exit(0)\n",
	} {
		if _, err := (Publint{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(edited)}, Target: target}); err == nil {
			t.Error("an edited script was read")
		}
	}
}

// TestAFolderIsLeftOutOnlyWhereEveryRuleIs: else the rule that stays would lose the package.
func TestAFolderIsLeftOutOnlyWhereEveryRuleIs(t *testing.T) {
	out, err := Publint{}.Build(wire.BuildRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "a"), entry("USE_FILES", wire.SeverityWarning, "b")}}},
		LeftOut:  []wire.RuleLeftOut{{Rule: "a", Folders: []string{"examples", "tools", ""}}, {Rule: "b", Folders: []string{"examples", ""}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Files[0].Text, `const LEFT_OUT = ["examples"]`) {
		t.Error("examples is not left out, or more is")
	}
	var kept []string
	for _, n := range out.NotDone {
		kept = append(kept, n.Rule+":"+strings.Join(n.Folders, ","))
	}
	if !slices.Equal(kept, []string{"a:tools,", "b:"}) {
		t.Errorf("not done is %q", kept)
	}
}

// TestAnEntryThePluginCannotCarryOutIsRefused: a key it does not know, or a value.
func TestAnEntryThePluginCannotCarryOutIsRefused(t *testing.T) {
	valued := entry(targetsKey, wire.SeverityError, "a")
	valued.Value = wire.Value("1")
	for _, e := range []wire.BuildEntry{entry("NO_SUCH_CODE", wire.SeverityError, "a"), valued} {
		if _, err := (Publint{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{e}}}}); err == nil {
			t.Errorf("build takes %q", e.Key)
		}
	}
}

func buildOf(t *testing.T, req wire.BuildRequest) (string, []string) {
	t.Helper()
	out, err := Publint{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	var missed []string
	for _, n := range out.NotDone {
		missed = append(missed, n.Rule+":"+n.What+":"+strings.Join(n.Folders, ","))
	}
	rules := ""
	for _, line := range strings.Split(out.Files[0].Text, "\n") {
		if said, ok := strings.CutPrefix(line, "const RULES = "); ok {
			rules = said
		}
	}
	return rules, missed
}

// TestARuleLeftOutEverywhereIsOff: gragas sends such a rule with no folders.
func TestARuleLeftOutEverywhereIsOff(t *testing.T) {
	gone := []wire.RuleLeftOut{{Rule: "a", Folders: []string{}}}
	rules, missed := buildOf(t, wire.BuildRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "a"), entry("USE_TYPE", wire.SeverityError, "a")}}},
		LeftOut:  gone,
	})
	if rules != `{"USE_TYPE":"off","targets":"off"}` || len(missed) != 0 {
		t.Errorf("one rule alone: %s, not done %q", rules, missed)
	}
	shared := entry(targetsKey, wire.SeverityError, "a")
	shared.Rules = []string{"a", "b"}
	rules, missed = buildOf(t, wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{shared}}}, LeftOut: gone})
	if rules != `{"targets":"error"}` || !slices.Equal(missed, []string{"a:leave-out:"}) {
		t.Errorf("a shared entry: %s, not done %q", rules, missed)
	}
	// A folder is left out where each rule is left out of it or of everywhere.
	out, err := Publint{}.Build(wire.BuildRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry(targetsKey, wire.SeverityError, "a"), entry("USE_TYPE", wire.SeverityError, "b")}}},
		LeftOut:  []wire.RuleLeftOut{{Rule: "a", Folders: []string{}}, {Rule: "b", Folders: []string{"examples"}}},
	})
	if err != nil || !strings.Contains(out.Files[0].Text, `const LEFT_OUT = ["examples"]`) {
		t.Errorf("examples is not left out: %v", err)
	}
	// An entry that names no rule stays on in every folder.
	bare := entry("USE_TYPE", wire.SeverityError, "a")
	bare.Rules = []string{}
	out, err = Publint{}.Build(wire.BuildRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{bare, entry(targetsKey, wire.SeverityError, "a")}}},
		LeftOut:  []wire.RuleLeftOut{{Rule: "a", Folders: []string{"examples"}}},
	})
	if err != nil || !strings.Contains(out.Files[0].Text, "const LEFT_OUT = []") {
		t.Errorf("a folder is left out beside an entry with no rule: %v", err)
	}
}

// TestOnlyTheRootPackageLowersALevel: the script has one set for every package.
func TestOnlyTheRootPackageLowersALevel(t *testing.T) {
	off := entry("FILE_INVALID_FORMAT", wire.SeverityError, "a")
	off.Off = true
	both := func(root, x []wire.BuildEntry) (string, []string) {
		return buildOf(t, wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: root}, {Folder: "x", Entries: x}}})
	}
	rules, missed := both(nil, []wire.BuildEntry{off})
	if rules != `{}` || !slices.Contains(missed, "a:leave-out:x") {
		t.Errorf("off in x: %s, not done %q", rules, missed)
	}
	rules, missed = both(nil, []wire.BuildEntry{entry("USE_TYPE", wire.SeverityWarning, "a")})
	if rules != `{}` || !slices.Contains(missed, "a:level-warn:x") {
		t.Errorf("warning in x: %s, not done %q", rules, missed)
	}
	rules, _ = both([]wire.BuildEntry{off}, nil)
	if rules != `{"FILE_INVALID_FORMAT":"off"}` {
		t.Errorf("off at the root: %s", rules)
	}
	rules, _ = both([]wire.BuildEntry{entry("USE_TYPE", wire.SeverityWarning, "a")}, []wire.BuildEntry{entry("USE_TYPE", wire.SeverityError, "a")})
	if rules != `{"USE_TYPE":"error"}` {
		t.Errorf("error in x: %s", rules)
	}
}
