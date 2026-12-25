package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestProjectDecisions is compare and leaving out, of a package below the repository's root.
func TestProjectDecisions(t *testing.T) {
	entry := func(key string, rules ...string) wire.PresetEntry {
		return wire.PresetEntry{
			Key: key, Target: "source", Severity: wire.SeverityError, Rules: rules,
			Value: wire.Value(`{"pattern":"eval($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`),
		}
	}
	packages := []packageEntries{{Folder: "apps/web", Entries: []wire.PresetEntry{
		entry("same", "a", "shared"), entry("soft", "b"), entry("other", "c"), entry("gone", "d"),
	}}}
	doc := func(id, severity, pattern string) string {
		return "id: " + id + "\nlanguage: TypeScript\nseverity: " + severity + "\nrule:\n  pattern: " + pattern + "\n"
	}
	text := doc("same", "error", "eval($A)") + "---\n" + doc("soft", "warning", "eval($A)") + "---\n" +
		doc("other", "error", "exec($A)") + "---\n" + doc("mine", "error", "exec($A)")
	got := compare(compareRequest{Packages: packages, Own: []wire.File{{Path: "rules/own.yml", Data: &wire.Bytes{Data: []byte(text)}}}})
	var said []string
	for _, l := range got.Lines {
		said = append(said, l.Rule+" "+l.Verdict+" "+strconv.FormatBool(l.Looser != nil && *l.Looser)+" "+strconv.Itoa(l.Line))
	}
	want := []string{"a covered false 3", "shared covered false 3", "b weaker true 9", " extra false 19"}
	if !slices.Equal(said, want) {
		b, _ := json.Marshal(got)
		t.Errorf("compare = %q, want %q: %s", said, want, b)
	}
	if len(got.Missing) != 1 || got.Missing[0].Rule != "d" {
		t.Errorf("missing = %+v, want d alone", got.Missing)
	}
	// other matches something else: unread, never covered.
	if len(got.Unread) != 1 {
		t.Errorf("unread = %+v, want other alone", got.Unread)
	}

	kept, ignores, missed := leaveOut(packages, []decision{
		{Rule: "a"}, {Rule: "b", Folders: []string{"apps/web/src/dev"}}, {Rule: "c", Folders: []string{"apps"}},
	})
	var keys []string
	for _, e := range kept[0].Entries {
		keys = append(keys, e.Key)
	}
	// same stays on for shared; other goes whole, so it takes no ignores.
	if !slices.Equal(keys, []string{"same", "soft", "gone"}) {
		t.Errorf("kept = %q", keys)
	}
	if !maps.EqualFunc(ignores, map[string][]string{"soft": {"apps/web/src/dev/**"}}, slices.Equal) {
		t.Errorf("ignores = %v", ignores)
	}
	if len(missed) != 1 || missed[0].Rule != "a" {
		t.Errorf("not_done = %+v, want a alone", missed)
	}
}
