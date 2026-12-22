package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// mergeRefusal merges project into preset and is the words of the refusal, "" where it is taken.
func mergeRefusal(t *testing.T, preset, project string) string {
	t.Helper()
	_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Preset:  []wire.File{file("golangci.json", []byte(preset))},
		Project: []wire.File{file("golangci.json", []byte(project))}})
	if err == nil {
		return ""
	}
	var we *wire.Error
	if !asWire(err, &we) || we.Path != "/project/0" {
		t.Fatalf("want a refusal at /project/0, got %v", err)
	}
	return we.Message
}

// An exclusion on a linter of the rulebook is taken where it names a path, and is an entry that holds its rows. One on
// another linter needs none.
func TestAnExclusionWithAPathIsTakenAndAnswered(t *testing.T) {
	const project = `{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path":"^gen/"},{"linters":["gocritic"],"text":"x"}],"paths":["\\.pb\\.go$"]}}}`
	if why := mergeRefusal(t, listPreset, project); why != "" {
		t.Fatalf("refused: %s", why)
	}
	got := shown(t, nil, string(merged(t, []byte(listPreset), []byte(project))))
	for _, want := range []string{
		`linters.exclusions.paths=on ["\\.pb\\.go$"]`,
		`linters.exclusions.rules=on [{"linters":["errcheck"],"path":"^gen/"},{"linters":["gocritic"],"text":"x"}]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("entries\n%s\nwant them to hold\n%s", got, want)
		}
	}
}

// Without a path, or with one that matches everything, an exclusion switches a linter of the rulebook off.
func TestAnExclusionThatCoversEverythingIsRefused(t *testing.T) {
	for name, c := range map[string]struct{ exclusions, names string }{
		"no path":               {`{"rules":[{"linters":["errcheck"],"text":"x"}]}`, "errcheck"},
		"no path, cased":        {`{"Rules":[{"Linters":["ErrCheck"],"source":"x"}]}`, "errcheck"},
		"no linters and none":   {`{"rules":[{"text":"x"}]}`, "errcheck"},
		"except alone":          {`{"rules":[{"linters":["errcheck"],"path-except":"^a/"}]}`, "errcheck"},
		"every path":            {`{"rules":[{"linters":["errcheck"],"path":".*"}]}`, "errcheck"},
		"every go file":         {`{"rules":[{"linters":["depguard"],"path":"\\.go$"}]}`, "depguard"},
		"not a regexp":          {`{"rules":[{"linters":["errcheck"],"path":"("}]}`, "errcheck"},
		"paths of everything":   {`{"paths":["."]}`, "linters.exclusions.paths"},
		"paths except":          {`{"paths-except":["^a/"]}`, "linters.exclusions.paths-except"},
		"the tool's own preset": {`{"presets":["std-error-handling"]}`, "linters.exclusions.presets"},
		"rows that are no list": {`{"rules":{"path":"^a/"}}`, "linters.exclusions.rules"},
	} {
		if why := mergeRefusal(t, listPreset, `{"linters":{"exclusions":`+c.exclusions+`}}`); !strings.Contains(why, c.names) {
			t.Errorf("%s: want a refusal naming %s, got %q", name, c.names, why)
		}
	}
	if why := mergeRefusal(t, listPreset, `{"linters.exclusions.rules":[{"linters":["errcheck"]}]}`); !strings.Contains(why, "errcheck") {
		t.Errorf("a dotted key: got %q", why)
	}
}

// A setting the rulebook holds is not replaced; one it does not hold is taken.
func TestASettingOfTheRulebookIsNotReplaced(t *testing.T) {
	const preset = `{"version":"2","linters":{"enable":["errcheck"],"settings":{"errcheck":{"check-blank":true}}}}`
	if why := mergeRefusal(t, preset, `{"linters":{"settings":{"errcheck":{"check-blank":false}}}}`); !strings.Contains(why, "linters.settings.errcheck.check-blank") {
		t.Errorf("want a refusal naming the setting, got %q", why)
	}
	if why := mergeRefusal(t, preset, `{"linters":{"settings":{"errcheck":{"check-blank":true,"check-type-assertions":true}}}}`); why != "" {
		t.Errorf("a setting the preset does not hold: refused: %s", why)
	}
}

// A linter disabled by a name the tool does not take is not two entries; a key written in two shapes is not read.
func TestEntriesOfOddSpellings(t *testing.T) {
	got := shown(t, nil, "linters:\n  enable: [revive]\n  disable: [Revive]\n  settings:\n    revive: {rules: []}\n")
	if want := `revive=on {"rules":[]}`; got != want {
		t.Errorf("entries\n%s\nwant\n%s", got, want)
	}
	for _, text := range []string{
		"linters:\n  settings:\n    depguard: null\nlinters.settings.depguard.rules.main.deny: [{pkg: a}]\n",
		"linters.settings.depguard.rules.main.deny: [{pkg: a}]\nlinters:\n  settings:\n    depguard: null\n",
	} {
		if _, err := newTest(t).Entries(wire.EntriesRequest{Gathered: gathered(nil, cfg(".golangci.yml", text)), Target: "source"}); err == nil {
			t.Errorf("read: %q", text)
		}
	}
}

// The tool keeps the last revive row of a name, so a second one would replace the rulebook's.
func TestAReviveRuleOfTheRulebookIsNotReplaced(t *testing.T) {
	const preset = `{"version":"2","linters":{"enable":["revive"],"settings":{"revive":{"rules":[{"name":"exported"}]}}}}`
	if why := mergeRefusal(t, preset, `{"linters":{"settings":{"revive":{"rules":[{"name":"exported","disabled":true}]}}}}`); !strings.Contains(why, "linters.settings.revive.rules") {
		t.Errorf("want a refusal, got %q", why)
	}
	if why := mergeRefusal(t, preset, `{"linters":{"settings":{"revive":{"rules":[{"name":"error-return"}]}}}}`); why != "" {
		t.Errorf("another rule: refused: %s", why)
	}
}

// The tool splits a disable written as a string on the comma, and fast-only drops each slow linter from the set.
func TestALinterIsNotTurnedOffBesideTheLists(t *testing.T) {
	for project, names := range map[string]string{
		`{"linters":{"disable":"errcheck"}}`:                                       "linters.disable",
		`{"Linters.Disable":"govet,errcheck"}`:                                     "linters.disable",
		`{"linters":{"fast-only":true}}`:                                           "linters.fast-only",
		`{"linters.fast-only":true}`:                                               "linters.fast-only",
		`{"linters":{"Fast-Only":"true"}}`:                                         "linters.fast-only",
		`{"linters":{"settings":{"depguard":{"rules":{"main.files":["!$all"]}}}}}`: "depguard.rules.main.files",
		`{"linters.settings.depguard.rules.main.allow":["io/ioutil"]}`:             "depguard.rules.main.allow",
	} {
		if why := mergeRefusal(t, listPreset, project); !strings.Contains(why, names) {
			t.Errorf("%s: want a refusal naming %s, got %q", project, names, why)
		}
	}
	if why := mergeRefusal(t, listPreset, `{"linters":{"fast-only":false,"disable":["gocritic"]}}`); why != "" {
		t.Errorf("refused: %s", why)
	}
}
