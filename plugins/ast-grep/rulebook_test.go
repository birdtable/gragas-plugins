package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A project rule with a rulebook rule's id may repeat it, and nothing more: a member that wins over the rulebook's, or
// one added that narrows the rule, is refused with the rule's id.
func TestAProjectCannotChangeARuleOfTheRulebook(t *testing.T) {
	for name, rule := range map[string]string{
		"another severity":     `{"id":"b","severity":"off"}`,
		"another pattern":      `{"id":"b","rule":{"pattern":"never($X)"}}`,
		"a member of the rule": `{"id":"b","rule":{"kind":"string"}}`,
		"ignored files":        `{"id":"b","ignores":["**"]}`,
		"another case":         `{"id":"b","Severity":"off"}`,
	} {
		_, err := merger{}.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("rules.yml", `{"rules":[`+rule+`]}`)}})
		if refusedAt(err) != "/project/0" || !strings.Contains(err.Error(), "rule b") {
			t.Errorf("%s: want a refusal at /project/0 naming rule b, got %v", name, err)
		}
	}
}

// A rule written again as the rulebook has it changes nothing.
func TestAProjectMayRepeatARuleOfTheRulebook(t *testing.T) {
	got, err := merger{}.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("rules.yml", `{"rules":[{"id":"b","severity":"warning"}]}`)}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"b","language":"JavaScript","severity":"warning","rule":{"pattern":"b($X)"}}`; !strings.Contains(got.Files[0].Text, want) {
		t.Errorf("got %q, want it to hold %s", got.Files[0].Text, want)
	}
}
