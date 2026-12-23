package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key, options string) wire.PresetEntry {
	return wire.PresetEntry{
		Key: key, Target: "source", Severity: "error", Rules: []string{"a.b.1"},
		Value: json.RawMessage(`{"pattern":"f($A)"}`), Options: json.RawMessage(options),
	}
}

func written(t *testing.T, entries ...wire.PresetEntry) string {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Preset(wire.PresetRequest{ToolVersion: "0.51.0", Entries: entries, Inputs: []wire.File{}})
	if err != nil {
		t.Fatal(err)
	}
	return r.Files[0].Text
}

// TestAnEmptyIgnoresIsLeftOut: a rule whose one spared place is not named holds everywhere, and keeps what it judges.
func TestAnEmptyIgnoresIsLeftOut(t *testing.T) {
	got := written(t, entry("x", `{"language":"go","files":["a/**"],"ignores":[]}`))
	if strings.Contains(got, "ignores") || !strings.Contains(got, "a/**") || !strings.Contains(got, "id: x") {
		t.Fatalf("an empty ignores: %s", got)
	}
	if got := written(t, entry("x", `{"language":"go","ignores":["cmd/**"]}`)); !strings.Contains(got, "cmd/**") {
		t.Fatalf("what is left of ignores is gone: %s", got)
	}
}

// TestACompletedEntryIsMerged: it takes the place of the rule of its id, and one that waited is added.
func TestACompletedEntryIsMerged(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	preset := written(t, entry("held", `{"language":"go"}`), entry("other", `{"language":"go"}`))
	r, err := p.(interface {
		Merge(wire.MergeRequest) (wire.MergeResponse, error)
	}).Merge(wire.MergeRequest{
		ToolVersion: "0.51.0",
		Preset:      []wire.File{{Path: rulesFile, Data: wire.Bytes{Data: []byte(preset)}}},
		Entries: []wire.PresetEntry{
			entry("held", `{"language":"go","ignores":["term/**"]}`),
			entry("waited", `{"language":"go","files":["cli/**"]}`),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := r.Files[0].Text
	for _, want := range []string{"term/**", "cli/**", `"id":"other"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %s in: %s", want, got)
		}
	}
	if n := strings.Count(got, `"id":"held"`); n != 1 {
		t.Fatalf("held stands %d times: %s", n, got)
	}
}
