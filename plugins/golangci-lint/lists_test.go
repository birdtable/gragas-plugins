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

// What would take an entry of the rulebook out, or contradict one, is refused by the entry's name.
func TestAProjectThatTakesAnEntryOfTheRulebookOutIsRefused(t *testing.T) {
	for name, c := range map[string]struct{ project, names string }{
		"a linter disabled":               {`{"linters":{"disable":["errcheck"]}}`, "errcheck"},
		"a linter disabled, another case": {`{"Linters":{"Disable":["ErrCheck"]}}`, "errcheck"},
		"a linter disabled, a dotted key": {`{"linters.disable":["errcheck"]}`, "errcheck"},
		"another case of a list":          {`{"linters":{"Enable":["gocritic"]}}`, "enable"},
		"a deny row with another message": {`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"fine"}]}}}}}}`, "io/ioutil"},
		"an allow beside the deny":        {`{"linters":{"settings":{"depguard":{"rules":{"main":{"allow":["io/ioutil"]}}}}}}`, "main.allow"},
		"the files of a rule":             {`{"linters":{"settings":{"depguard":{"rules":{"main":{"files":["!$all"]}}}}}}`, "main.files"},
		"a forbid row with another msg":   {`{"linters":{"settings":{"forbidigo":{"forbid":[{"pattern":"^print$","msg":"x"}]}}}}`, "^print$"},
		"a severity row left out":         {`{"severity":{"rules":[]}}`, "errcheck"},
		"files by a dotted key":           {`{"linters":{"settings":{"depguard":{"rules":{"main.files":["!$all"]}}}}}`, "main.files"},
		"allow by a dotted key, cased":    {`{"linters":{"settings":{"depguard":{"rules":{"Main.Allow":["io/ioutil"]}}}}}`, "main.allow"},
		"list-mode dotted from the root":  {`{"Linters.Settings.depguard.rules.MAIN.list-mode":"lax"}`, "main.list-mode"},
		"a list written as null":          {`{"linters":{"enable":null}}`, "/linters/enable"},
		"a list written as a string":      {`{"linters":{"enable":"gocritic"}}`, "/linters/enable"},
		"the parent of lists as null":     {`{"linters":{"settings":null}}`, "/linters/settings"},
		"a severity row put first": {`{"severity":{"rules":[{"linters":["errcheck"],"severity":"info"},{"linters":["errcheck"],"severity":"warning"}]}}`,
			"severity.rules"},
	} {
		_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{file("golangci.json", []byte(listPreset))},
			Project: []wire.File{file("golangci.json", []byte(c.project))}})
		var we *wire.Error
		if err == nil || !asWire(err, &we) || we.Path != "/project/0" || !strings.Contains(strings.ToLower(we.Message), c.names) {
			t.Errorf("%s: want a refusal at /project/0 naming %s, got %v", name, c.names, err)
		}
	}
}

// The tool ignores the case of a key in a row of a list too: a row is paired by its member however it is cased, and a
// row that writes one key twice in two cases is not read.
func TestARowsKeysAreReadWithoutCase(t *testing.T) {
	const preset = `{"version":"2","linters":{"enable":["errcheck","revive"],"settings":{"revive":{"rules":[{"name":"exported"}]}}}}`
	for project, names := range map[string]string{
		`{"linters":{"settings":{"revive":{"rules":[{"Name":"exported","Disabled":true}]}}}}`:      "linters.settings.revive.rules",
		`{"linters":{"exclusions":{"rules":[{"path":"^a/","Path":".*","linters":["errcheck"]}]}}}`: "path",
	} {
		if why := mergeRefusal(t, preset, project); !strings.Contains(why, names) {
			t.Errorf("%s: want a refusal naming %s, got %q", project, names, why)
		}
	}
	if why := mergeRefusal(t, listPreset, `{"linters":{"settings":{"forbidigo":{"forbid":[{"Pattern":"^print$","msg":"x"}]}}}}`); !strings.Contains(why, "^print$") {
		t.Errorf("a forbid row: got %q", why)
	}
}

// A project's file may not hide what a linter of the rulebook finds, or turn off one the tool has on by its own default.
func TestAProjectDoesNotHideFindingsOrDropADefaultLinter(t *testing.T) {
	for project, names := range map[string]string{
		`{"issues":{"new":true}}`:                 "issues.new",
		`{"issues":{"new-from-rev":"HEAD~1"}}`:    "issues.new-from-rev",
		`{"issues.new-from-merge-base":"main"}`:   "issues.new-from-merge-base",
		`{"Issues":{"New-From-Patch":"p.diff"}}`:  "issues.new-from-patch",
		`{"run":{"tests":false}}`:                 "run.tests",
		`{"run.tests":"false"}`:                   "run.tests",
		`{"issues":{"fix":true}}`:                 "issues.fix",
		`{"Issues.Fix":true}`:                     "issues.fix",
		`{"run":{"modules-download-mode":"mod"}}`: "run.modules-download-mode",
		`{"Run.Modules-Download-Mode":"mod"}`:     "run.modules-download-mode",
		`{"linters":{"disable":["govet"]}}`:       "govet",
		`{"linters":{"default":"none"}}`:          "linters.default",
		`{"Linters.Default":"Fast"}`:              "linters.default",
	} {
		if why := mergeRefusal(t, listPreset, project); !strings.Contains(why, names) {
			t.Errorf("%s: want a refusal naming %s, got %q", project, names, why)
		}
	}
	for _, project := range []string{`{"run":{"tests":true}}`, `{"linters":{"default":"standard","disable":["gocritic"]}}`, `{"linters":{"default":"all"}}`} {
		if why := mergeRefusal(t, listPreset, project); why != "" {
			t.Errorf("%s: refused: %s", project, why)
		}
	}
	const same = `{"version":"2","run":{"tests":false},"issues":{"new-from-rev":"v1"},"linters":{"default":"none","enable":["errcheck"]}}`
	if why := mergeRefusal(t, same, `{"run":{"tests":false},"issues":{"new-from-rev":"v1"},"linters":{"default":"none","disable":["govet"]}}`); why != "" {
		t.Errorf("the preset's own values: refused: %s", why)
	}
}

// A cap on the report that the rulebook sets is not the project's to change; one it does not set is.
func TestACapTheRulebookSetsIsNotChanged(t *testing.T) {
	const preset = `{"version":"2","linters":{"enable":["errcheck"]},"issues":{"max-issues-per-linter":0,"max-same-issues":0,"uniq-by-line":false}}`
	for project, names := range map[string]string{
		`{"issues":{"max-issues-per-linter":1}}`: "issues.max-issues-per-linter",
		`{"issues.max-same-issues":1}`:           "issues.max-same-issues",
		`{"Issues":{"Uniq-By-Line":true}}`:       "issues.uniq-by-line",
	} {
		if why := mergeRefusal(t, preset, project); !strings.Contains(why, names) {
			t.Errorf("%s: want a refusal naming %s, got %q", project, names, why)
		}
	}
	if why := mergeRefusal(t, listPreset, `{"issues":{"max-issues-per-linter":1}}`); why != "" {
		t.Errorf("a cap the preset does not set: refused: %s", why)
	}
}

// The tool's schema still lists staticcheck's old names, so a disable of one is a disable of staticcheck.
func TestAnOldNameOfStaticcheckIsItsDisable(t *testing.T) {
	for _, name := range []string{"gosimple", "Stylecheck"} {
		if why := mergeRefusal(t, listPreset, `{"linters":{"disable":["`+name+`"]}}`); !strings.Contains(why, "staticcheck") {
			t.Errorf("%s: want a refusal naming staticcheck, got %q", name, why)
		}
	}
}

// An exclusion row that names staticcheck by an old name excludes staticcheck.
func TestAnExclusionByAnOldNameOfStaticcheckIsItsOwn(t *testing.T) {
	if why := mergeRefusal(t, listPreset, `{"linters":{"exclusions":{"rules":[{"linters":["gosimple"]}]}}}`); !strings.Contains(why, "staticcheck") {
		t.Errorf("want a refusal naming staticcheck, got %q", why)
	}
}

// A generated header silences no linter where the rulebook says so: its value is held. Where the rulebook says nothing,
// the project's is taken and shows as an entry. A null is a value too, and what hides nothing is taken.
func TestWhatTheRulebookSaysOfIssuesAndExclusionsIsHeld(t *testing.T) {
	const preset = `{"version":"2","linters":{"enable":["errcheck"],"exclusions":{"generated":"disable"}},"issues":{"uniq-by-line":false}}`
	for project, names := range map[string]string{
		`{"linters":{"exclusions":{"generated":"lax"}}}`: "linters.exclusions.generated",
		`{"Linters.Exclusions.Generated":"strict"}`:      "linters.exclusions.generated",
		`{"issues":{"uniq-by-line":null}}`:               "issues.uniq-by-line",
	} {
		if why := mergeRefusal(t, preset, project); !strings.Contains(why, names) {
			t.Errorf("%s: want a refusal naming %s, got %q", project, names, why)
		}
	}
	const project = `{"linters":{"exclusions":{"generated":"lax"}},"issues":{"new":false,"new-from-rev":""}}`
	if why := mergeRefusal(t, listPreset, project); why != "" {
		t.Fatalf("refused: %s", why)
	}
	if got := shown(t, nil, string(merged(t, []byte(listPreset), []byte(project)))); !strings.Contains(got, `linters.exclusions.generated=on "lax"`) {
		t.Errorf("entries\n%s\nwant the generated one", got)
	}
}
