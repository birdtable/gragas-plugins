package main

import (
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
	if got := coreRule("trial-bans/no-restricted-syntax"); got != syntaxRule {
		t.Errorf("a finding under the second name is keyed %q", got)
	}
	if got := coreRule("trial-bans/eqeqeq"); got != "trial-bans/eqeqeq" {
		t.Errorf("a rule that holds no bans is renamed to %q", got)
	}
}
