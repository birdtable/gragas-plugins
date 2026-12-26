package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// listPreset is a rulebook's file with an entry in each list a project adds to, and in one it does not.
const listPreset = `{"version":"2","linters":{"enable":["depguard","errcheck"],"settings":{
"depguard":{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"deprecated"}]}}},
"forbidigo":{"forbid":[{"pattern":"^print$","msg":"log it"}]}}},
"severity":{"default":"error","rules":[{"linters":["errcheck"],"severity":"warning"}]}}`

// listAt is the list at keys of the merge of project into listPreset, as compact JSON.
func listAt(t *testing.T, project string, keys ...string) string {
	t.Helper()
	var doc any
	if err := json.Unmarshal(merged(t, []byte(listPreset), []byte(project)), &doc); err != nil {
		t.Fatal(err)
	}
	for _, k := range keys {
		doc = doc.(map[string]any)[k]
	}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A linter the project adds joins the rulebook's: none of them is switched off. A linter written again is once.
func TestAProjectAddsToTheEnabledLinters(t *testing.T) {
	got := listAt(t, `{"linters":{"enable":["gocritic","errcheck"]}}`, "linters", "enable")
	if want := `["depguard","errcheck","gocritic"]`; got != want {
		t.Errorf("enable %s, want %s", got, want)
	}
}

// A deny row the project adds joins the rulebook's rows of that depguard rule.
func TestAProjectAddsToDepguardsDeny(t *testing.T) {
	got := listAt(t, `{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"unsafe","desc":"no"},{"pkg":"io/ioutil","desc":"deprecated"}]}}}}}}`,
		"linters", "settings", "depguard", "rules", "main", "deny")
	if want := `[{"desc":"deprecated","pkg":"io/ioutil"},{"desc":"no","pkg":"unsafe"}]`; got != want {
		t.Errorf("deny %s, want %s", got, want)
	}
}

// A forbid row the project adds joins the rulebook's.
func TestAProjectAddsToForbidigosForbid(t *testing.T) {
	got := listAt(t, `{"linters":{"settings":{"forbidigo":{"forbid":[{"pattern":"^panic$"}]}}}}`,
		"linters", "settings", "forbidigo", "forbid")
	if want := `[{"msg":"log it","pattern":"^print$"},{"pattern":"^panic$"}]`; got != want {
		t.Errorf("forbid %s, want %s", got, want)
	}
}

// A list that is not joined is taken where it starts with the rulebook's entries, so what follows cannot come first.
func TestAProjectMayExtendAnotherListAfterTheRulebooksEntries(t *testing.T) {
	got := listAt(t, `{"severity":{"rules":[{"linters":["errcheck"],"severity":"warning"},{"linters":["gocritic"],"severity":"info"}]}}`,
		"severity", "rules")
	if want := `[{"linters":["errcheck"],"severity":"warning"},{"linters":["gocritic"],"severity":"info"}]`; got != want {
		t.Errorf("severity rules %s, want %s", got, want)
	}
}

// A row the project writes over one of the rulebook's takes its place, once: compare answers what it weakens.
func TestAProjectsRowTakesTheRulebooksPlace(t *testing.T) {
	got := listAt(t, `{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"fine"}]}}}}}}`,
		"linters", "settings", "depguard", "rules", "main", "deny")
	if want := `[{"desc":"fine","pkg":"io/ioutil"}]`; got != want {
		t.Errorf("deny %s, want %s", got, want)
	}
}

// What a project's file may not say at all is refused at the file, by the key's name.
func TestAKeyThatIsThePluginsIsRefused(t *testing.T) {
	for project, names := range map[string]string{
		`{"issues":{"fix":true}}`:                 "issues.fix",
		`{"Issues.Fix":true}`:                     "issues.fix",
		`{"run":{"modules-download-mode":"mod"}}`: "run.modules-download-mode",
		`{"Run.Modules-Download-Mode":"mod"}`:     "run.modules-download-mode",
	} {
		_, err := own(t, []byte(listPreset), []byte(project))
		var we *wire.Error
		if err == nil || !asWire(err, &we) || we.Path != "/own/0" || !strings.Contains(we.Message, names) {
			t.Errorf("%s: want a refusal at /own/0 naming %s, got %v", project, names, err)
		}
	}
}

// An exclusion the project writes is an entry that holds its rows.
func TestAnExclusionIsTakenAndAnswered(t *testing.T) {
	const project = `{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path":"^gen/"},{"linters":["gocritic"],"path":"^gen/","text":"x"}],"paths":["\\.pb\\.go$"]}}}`
	got := shown(t, nil, string(merged(t, []byte(listPreset), []byte(project))))
	for _, want := range []string{
		`linters.exclusions.paths=on ["\\.pb\\.go$"]`,
		`linters.exclusions.rules=on [{"linters":["errcheck"],"path":"^gen/"},{"linters":["gocritic"],"path":"^gen/","text":"x"}]`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("entries\n%s\nwant them to hold\n%s", got, want)
		}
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
