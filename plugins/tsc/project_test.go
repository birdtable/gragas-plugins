package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestProjectDecisions is compare and leaving out, of a package below the repository's root.
func TestProjectDecisions(t *testing.T) {
	entry := func(key, value string, rules ...string) wire.PresetEntry {
		return wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: rules}
	}
	packages := []packageEntries{{Folder: "apps/web", Entries: []wire.PresetEntry{
		entry("noImplicitAny", "true", "any"),
		entry("skipLibCheck", "false", "libs"),
		entry("noUnusedLocals", "true", "unused", "dead"),
		entry("noImplicitReturns", "true", "returns"),
		entry("target", `"es2022"`, "target"),
	}}}
	exit := 0
	printed := wire.Result{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(
		`{"compilerOptions":{"strict":true,"skipLibCheck":true,"target":"es5","noImplicitOverride":true}}`)}}
	got := compare(compareRequest{Packages: packages, Printed: map[string]wire.Result{"apps/web": printed}})
	var said []string
	for _, l := range got.Lines {
		said = append(said, l.Rule+" "+l.Verdict+" "+strconv.FormatBool(l.Looser != nil && *l.Looser))
	}
	// strict sets noImplicitAny; strict itself is a check the rule book did not ask for, and so is noImplicitOverride.
	want := []string{"any covered false", "libs weaker true", " extra false", " extra false"}
	if !slices.Equal(said, want) {
		b, _ := json.Marshal(got)
		t.Errorf("compare = %q, want %q: %s", said, want, b)
	}
	var missing []string
	for _, m := range got.Missing {
		missing = append(missing, m.Rule)
	}
	if !slices.Equal(missing, []string{"unused", "dead", "returns"}) {
		t.Errorf("missing = %q", missing)
	}
	// target has another value and no direction: unread, never covered.
	if len(got.Unread) != 1 {
		t.Errorf("unread = %+v, want target alone", got.Unread)
	}

	kept, offs, missed := leaveOut(packages, []decision{
		{Rule: "any"}, {Rule: "unused"}, {Rule: "libs", Folders: []string{"apps/web/src/gen"}}, {Rule: "target", Folders: []string{"apps"}},
	})
	var keys []string
	for _, k := range kept[0].Entries {
		keys = append(keys, k.Key)
	}
	if !slices.Equal(keys, []string{"skipLibCheck", "noUnusedLocals", "noImplicitReturns"}) {
		t.Errorf("kept = %q", keys)
	}
	if !slices.Equal(offs, []offOption{{Folder: "apps/web", Key: "noImplicitAny", Value: false}}) {
		t.Errorf("off options = %+v", offs)
	}
	// libs cannot be left out of a folder, unused stays for dead, and target has no value that turns it off.
	var not []string
	for _, n := range missed {
		not = append(not, n.Rule+" "+n.What)
	}
	if !slices.Equal(not, []string{"libs leave-out-folder", "unused leave-out-folder", "target leave-out"}) {
		t.Errorf("not_done = %q", not)
	}

	// A member of strict set off by itself takes checks away, and a value that cannot be read is unread.
	loose := printed
	loose.Stdout = &wire.Bytes{Data: []byte(`{"compilerOptions":{"strict":true,"strictNullChecks":false}}`)}
	got = compare(compareRequest{
		Packages: []packageEntries{{Folder: "apps/web", Entries: []wire.PresetEntry{entry("strict", "true", "strict"), entry("noImplicitAny", "", "any")}}},
		Printed:  map[string]wire.Result{"apps/web": loose},
	})
	if len(got.Lines) != 1 || got.Lines[0].Verdict != verdictWeaker || len(got.Unread) != 1 {
		t.Errorf("strict with a member off: %+v", got)
	}

	// Two entries of one option, one left out: it stays. So does a member that strict holds for another rule.
	_, offs, missed = leaveOut([]packageEntries{{Folder: "apps/web", Entries: []wire.PresetEntry{
		entry("noUnusedLocals", "true", "a"), entry("noUnusedLocals", "true", "b"),
		entry("strict", "true", "strict"), entry("noImplicitAny", "true", "any"),
	}}}, []decision{{Rule: "a"}, {Rule: "any"}})
	not = nil
	for _, n := range missed {
		not = append(not, n.Rule)
	}
	if len(offs) != 0 || !slices.Equal(not, []string{"a", "any"}) {
		t.Errorf("off options = %+v, not_done = %q", offs, not)
	}
}
