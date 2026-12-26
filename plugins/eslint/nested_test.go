package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// objectWith is the one object of the built file that holds every one of the texts, "" where none does.
func objectWith(built string, texts ...string) string {
	for _, o := range strings.Split(built, "\n  },\n") {
		all := true
		for _, text := range texts {
			all = all && strings.Contains(o, text)
		}
		if all {
			return o
		}
	}
	return ""
}

func builtWith(t *testing.T, req wire.BuildRequest) (string, []string) {
	t.Helper()
	req.ToolVersion = "10.16.0"
	got, err := buildPlugin(t).Build(req)
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, n := range got.NotDone {
		said = append(said, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
	}
	return got.Files[0].Text, said
}

func banOf(name, rule string, files []string) packageEntry {
	e := ofPackage("no-restricted-syntax:"+name, nil, files, []string{rule})
	e.Options = wire.Value(`{"selector":"` + name + `"}`)
	return e
}

// TestAPackageHoldsWithoutThePackagesBelowIt: a file belongs to its deepest package alone.
func TestAPackageHoldsWithoutThePackagesBelowIt(t *testing.T) {
	text, _ := builtWith(t, wire.BuildRequest{
		Packages: []packageEntries{
			{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars"}), ofPackage("complexity", wire.Value("10"), nil, []string{"size"})}},
			{Folder: "apps/web", Entries: []packageEntry{ofPackage("no-console", nil, nil, []string{"logs"})}},
		},
		Level:   []levelled{{Rule: "vars", Level: levelWarn, Folders: []string{}}},
		Changed: []changedValue{{Rule: "size", Key: "complexity", Target: "source", Value: wire.Value("20"), Folders: []string{}}},
		LeftOut: []wire.RuleLeftOut{{Rule: "vars", Folders: []string{"packages/a"}}},
	})
	for _, rule := range []string{`"no-var": [`, `"complexity": [`, `"no-var": "warn"`, `"no-var": "off"`} {
		o := objectWith(text, rule)
		if !strings.Contains(o, `"apps/web/**"`) || !strings.Contains(o, `"ignores"`) {
			t.Errorf("the root's %s reaches into apps/web:\n%s", rule, text)
		}
	}
}

// TestBansOfOneRuleInGroupsThatOverlapAreBothHeld: ESLint keeps the later setting of a rule, so the files of both get one
// object with both lists.
func TestBansOfOneRuleInGroupsThatOverlapAreBothHeld(t *testing.T) {
	text, _ := builtWith(t, wire.BuildRequest{Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{
		banOf("alpha", "a", nil), banOf("beta", "b", []string{"apps/web/src/**"}),
	}}}})
	both := objectWith(text, "[a/alpha]", "[b/beta]")
	if !strings.Contains(both, `["apps/web/**", "apps/web/src/**", "**/*.{`) {
		t.Errorf("no object holds both bans in the files of both:\n%s", text)
	}
	if strings.LastIndex(text, "[b/beta]") < strings.Index(text, "[a/alpha]") {
		t.Errorf("the object with both is not last:\n%s", text)
	}
}

// TestARuleAtReportBelowAFolderIsSaidForAKeyThatCannotBeSwitchedOff
func TestARuleAtReportBelowAFolderIsSaidForAKeyThatCannotBeSwitchedOff(t *testing.T) {
	_, said := builtWith(t, wire.BuildRequest{
		Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{ofPackage(directivesKey, nil, nil, []string{"waivers"})}}},
		Level:    []levelled{{Rule: "waivers", Level: levelReport, Folders: []string{"apps/web/src"}}},
	})
	if len(said) != 1 || said[0] != "waivers leave-out-folder apps/web/src" {
		t.Errorf("not_done = %q", said)
	}
}

// TestTheStorybookMainFileIsFoundInAPackageBelowTheConfig
func TestTheStorybookMainFileIsFoundInAPackageBelowTheConfig(t *testing.T) {
	text, _ := builtWith(t, wire.BuildRequest{Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{
		ofPackage(addonsRule, nil, nil, []string{"addons"}),
	}}}})
	if !strings.Contains(objectWith(text, addonsRule), `"**/.storybook/main.@(`) {
		t.Errorf("the main file of a package below is matched by no file:\n%s", text)
	}
}

// TestAWarningStandsOnTheFilesOfItsRule
func TestAWarningStandsOnTheFilesOfItsRule(t *testing.T) {
	typed := scopeMark + "typescript-eslint/no-floating-promises"
	text, _ := builtWith(t, wire.BuildRequest{
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{
			ofPackage(typed, nil, nil, []string{"promises"}), ofPackage("storybook/story-exports", nil, nil, []string{"stories"}),
		}}},
		Level: []levelled{{Rule: "promises", Level: levelWarn, Folders: []string{}}, {Rule: "stories", Level: levelWarn, Folders: []string{}}},
	})
	if o := objectWith(text, typed+`": "warn"`); !strings.Contains(o, typedGlob) || strings.Contains(o, flatFiles) {
		t.Errorf("a typed rule at warn is not on the TypeScript files:\n%s", text)
	}
	if o := objectWith(text, `"storybook/story-exports": "warn"`); !strings.Contains(o, "stories.@") || strings.Contains(o, flatFiles) {
		t.Errorf("a story rule at warn is not on the story files:\n%s", text)
	}
}

// TestAnEntryTwoRulesShareKeepsItsErrorWhileOneOfThemNeedsIt
func TestAnEntryTwoRulesShareKeepsItsErrorWhileOneOfThemNeedsIt(t *testing.T) {
	text, said := builtWith(t, wire.BuildRequest{
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars", "modern"})}}},
		Level:    []levelled{{Rule: "vars", Level: levelWarn, Folders: []string{}}},
	})
	if strings.Contains(text, `"no-var": "warn"`) || len(said) != 1 || said[0] != "vars level-warn " {
		t.Errorf("not_done = %q, built:\n%s", said, text)
	}
	text, said = builtWith(t, wire.BuildRequest{
		Packages: []packageEntries{{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars", "modern"})}}},
		Level:    []levelled{{Rule: "vars", Level: levelWarn, Folders: []string{}}, {Rule: "modern", Level: levelWarn, Folders: []string{}}},
	})
	if !strings.Contains(text, `"no-var": "warn"`) || len(said) != 0 {
		t.Errorf("both at warn: not_done = %q, built:\n%s", said, text)
	}
}

// TestOneBanOfTwoRulesIsJoinedWithBoth: two rules bind one syntax ban with different files, and where the files meet
// one object states the selector once, under both ids.
func TestOneBanOfTwoRulesIsJoinedWithBoth(t *testing.T) {
	text, said := builtWith(t, wire.BuildRequest{Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{
		banOf("alpha", "b", nil), banOf("alpha", "a", []string{"apps/web/src/**"}),
	}}}})
	both := objectWith(text, "[a, b/alpha]")
	if !strings.Contains(both, `["apps/web/**", "apps/web/src/**", "**/*.{`) || strings.Count(both, `"selector"`) != 1 || len(said) != 0 {
		t.Errorf("not_done = %q, no object holds the ban once under both rules:\n%s", said, text)
	}
}
