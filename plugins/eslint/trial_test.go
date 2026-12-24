package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestATrialBanReadsBackUnderItsRule: a ban under the rule's second name is an entry, and a finding of it is keyed,
// under the core rule. Risk: a trial ban that reports and matches no entry of the rulebook.
func TestATrialBanReadsBackUnderItsRule(t *testing.T) {
	printed := `{"rules":{"trial-bans/no-restricted-imports":[1,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}]}}`
	have := []wire.Result{{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(printed)}}}
	resp, err := readArgs(wire.EntriesResponse{Entries: []wire.Entry{{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityWarning}}}, have)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) != 1 || resp.Entries[0].Key != "no-restricted-imports:trial" || resp.Entries[0].Severity != wire.SeverityWarning {
		t.Errorf("the entry reads as %+v", resp.Entries)
	}
	// the printed rule says error: under the second name that is still a warning, and the core rule's entry wins
	printed = `{"rules":{"trial-bans/no-restricted-imports":[2,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}],"no-restricted-imports":[2,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}]}}`
	have[0].Stdout.Data = []byte(printed)
	resp, err = readArgs(wire.EntriesResponse{Entries: []wire.Entry{
		{Key: "no-restricted-imports", On: true, Severity: wire.SeverityError},
		{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityError},
	}}, have)
	if err != nil || len(resp.Entries) != 1 || resp.Entries[0].Severity != wire.SeverityError {
		t.Errorf("a ban under both names reads as %+v, %v", resp.Entries, err)
	}
	resp, err = readArgs(wire.EntriesResponse{Entries: []wire.Entry{{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityError}}}, have)
	if err != nil || len(resp.Entries) != 1 || resp.Entries[0].Severity != wire.SeverityWarning {
		t.Errorf("a ban under the second name alone reads as %+v, %v", resp.Entries, err)
	}
	if got := coreRule("trial-bans/no-restricted-syntax"); got != syntaxRule {
		t.Errorf("a finding under the second name is keyed %q", got)
	}
	if got := coreRule("trial-bans/eqeqeq"); got != "trial-bans/eqeqeq" {
		t.Errorf("a rule that holds no bans is renamed to %q", got)
	}
}

// TestTrialBansBesideAnEnforcedOne: trial bans of two severities are written as warnings beside the enforced ban, and
// an entry keyed under the second name is refused by name. Risk: a trial that stops a release, an entry written over.
func TestTrialBansBesideAnEnforcedOne(t *testing.T) {
	ban := func(name, severity, trial string) string {
		return `{"key":"no-restricted-imports:` + name + `","rules":["r.1"],"severity":"` + severity + `","target":"source","trial":` + trial + `,"options":{"paths":[{"name":"` + name + `"}]}}`
	}
	text := presetOf(t, presetRequest(ban("moment", "error", "false"), ban("lodash", "error", "true"), ban("axios", "warning", "true")))
	if !strings.Contains(text, "trial-bans/no-restricted-imports") {
		t.Errorf("no trial bans in the preset:\n%s", text)
	}
	for _, key := range []string{"trial-bans/eqeqeq", "trial-bans/no-restricted-imports"} {
		out := answer(t, presetRequest(ban("moment", "error", "false"), entry(key, "error", "")))
		if !strings.Contains(string(out), `"refused"`) || !strings.Contains(string(out), key) {
			t.Errorf("%s: answered %s, want it refused by name", key, out)
		}
	}
}
