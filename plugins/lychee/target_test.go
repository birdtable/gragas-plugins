package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func built(key, value string, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: rules},
		Files: []string{}, Exempt: []string{}}
}

func buildOf(packages ...wire.BuildPackage) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "0.24.2", Packages: packages}
}

func TestAnEntryOfAnotherTargetIsRefused(t *testing.T) {
	entry := built("some-rule", "true", "r")
	entry.Target = "elsewhere"
	_, err := Lychee{}.Build(buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{entry}}))
	if err == nil || !strings.Contains(err.Error(), "some-rule") {
		t.Errorf("an entry of another target answers %v, want a refusal naming it", err)
	}
}

// TestOneConfig holds what one config for a run cannot carry out: the root's entry is built, and a folder that asks
// otherwise, a rule left out and a rule that waits as a report are named. Risk: a project told a folder is checked
// another way than it is.
func TestOneConfig(t *testing.T) {
	req := buildOf(
		wire.BuildPackage{Folder: "docs", Entries: []wire.BuildEntry{built(entryKey, "false", "online")}},
		wire.BuildPackage{Folder: "", Entries: []wire.BuildEntry{built(entryKey, "true", "offline")}},
		wire.BuildPackage{Folder: "src"},
	)
	req.LeftOut = []wire.RuleLeftOut{{Rule: "offline", Folders: []string{"old"}, Until: "2027-01-01"}}
	req.Level = []wire.RuleLevel{{Rule: "online", Level: wire.SetReport, Folders: []string{}}}
	resp, err := Lychee{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Files[0].Text, "offline = true") {
		t.Errorf("the built file is not the root's: %s", resp.Files[0].Text)
	}
	got := map[string]bool{}
	for _, n := range resp.NotDone {
		got[n.Rule+" "+n.What+" "+strings.Join(n.Folders, ",")] = true
	}
	for _, want := range []string{"online change docs", "offline leave-out-folder old", "online level-report docs", "offline exempt src"} {
		if !got[want] {
			t.Errorf("not_done %v does not hold %q", got, want)
		}
	}
}
