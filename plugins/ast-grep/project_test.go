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
	entry := func(key string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{
			Key: key, Target: "source", Severity: wire.SeverityError, Rules: rules,
			Value: wire.Value(`{"pattern":"eval($A)"}`), Options: wire.Value(`{"language":"TypeScript","message":"no"}`),
		}}
	}
	packages := []wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{
		entry("same", "a", "shared"), entry("soft", "b"), entry("other", "c"), entry("gone", "d"),
	}}}
	doc := func(id, severity, pattern string) string {
		return "id: " + id + "\nlanguage: TypeScript\nseverity: " + severity + "\nrule:\n  pattern: " + pattern + "\n"
	}
	text := doc("same", "error", "eval($A)") + "---\n" + doc("soft", "warning", "eval($A)") + "---\n" +
		doc("other", "error", "exec($A)") + "---\n" + doc("mine", "error", "exec($A)")
	file := func(name, text string) wire.File {
		return wire.File{Path: name, Data: wire.Bytes{Data: []byte(text)}}
	}
	config := file("sgconfig.yml", "ruleDirs: [rules]\n")
	// The built file holds every rule but gone's.
	rules := file("rules.yml", doc("same", "error", "eval($A)")+"---\n"+doc("soft", "error", "eval($A)")+"---\n"+doc("other", "error", "eval($A)"))
	got := compare(wire.CompareRequest{Packages: packages, Built: []wire.File{rules}, Own: []wire.File{config, file("rules/own.yml", text)}})
	var said []string
	for _, l := range got.Lines {
		said = append(said, l.Rule+" "+string(l.Verdict)+" "+strconv.FormatBool(l.Looser != nil && *l.Looser)+" "+strconv.Itoa(l.Line))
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

	kept, ignores, missed := leaveOut(packages, []wire.RuleLeftOut{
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

	// A built file that gives the rule another severity does not give it.
	soft := file("rules.yml", doc("same", "warning", "eval($A)"))
	if got := compare(wire.CompareRequest{Packages: []wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{entry("same", "a")}}}, Built: []wire.File{soft}}); len(got.Missing) != 1 {
		t.Errorf("built at another severity: %+v", got)
	}

	// A rule no config loads is in no package's effect; one in a file that cannot be read is unread, not missing.
	alone := []wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{entry("same", "a")}}}
	for name, row := range map[string]struct {
		own                    []wire.File
		lines, missing, unread int
	}{
		"untouched":    {nil, 0, 0, 0},
		"not loaded":   {[]wire.File{config, file("apps/api/rules/own.yml", doc("same", "off", "eval($A)"))}, 0, 0, 0},
		"no config":    {[]wire.File{file("rules/own.yml", doc("same", "error", "eval($A)"))}, 0, 0, 1},
		"key twice":    {[]wire.File{config, file("rules/own.yml", doc("same", "error", "eval($A)")+"severity: off\n")}, 0, 0, 1},
		"nearest wins": {[]wire.File{config, file("apps/web/sgconfig.yml", "ruleDirs: [r]\n"), file("apps/web/r/own.yml", doc("same", "off", "eval($A)"))}, 1, 0, 0},
	} {
		got := compare(wire.CompareRequest{Packages: alone, Built: []wire.File{rules}, Own: row.own})
		if len(got.Lines) != row.lines || len(got.Missing) != row.missing || len(got.Unread) != row.unread {
			t.Errorf("%s: %+v", name, got)
		}
	}

	// An id stays on where another rule or package needs it, goes where every rule on it is left out, and a folder's
	// name is not read as a glob.
	two := []wire.BuildPackage{
		{Folder: "", Entries: []wire.BuildEntry{entry("one", "a"), entry("one", "b"), entry("root", "r")}},
		{Folder: "apps/web", Entries: []wire.BuildEntry{entry("root", "s"), entry("both", "c", "d")}},
	}
	_, ignores, missed = leaveOut(two, []wire.RuleLeftOut{
		{Rule: "a"}, {Rule: "r"}, {Rule: "c", Folders: []string{"apps/web/[id]"}}, {Rule: "d", Folders: []string{"apps/web/[id]"}},
	})
	if !maps.EqualFunc(ignores, map[string][]string{"both": {"apps/web/[[]id[]]/**"}}, slices.Equal) {
		t.Errorf("ignores = %v", ignores)
	}
	var not []string
	for _, n := range missed {
		not = append(not, n.Rule)
	}
	if !slices.Equal(not, []string{"a", "r"}) {
		t.Errorf("not_done = %q", not)
	}
}
