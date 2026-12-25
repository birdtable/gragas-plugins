package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestProjectDecisions is compare and leaving out, of a package below the repository's root.
func TestProjectDecisions(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	entry := func(key, value string, rules ...string) packageEntry {
		out := packageEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: rules}}
		if value != "" {
			out.Value = wire.Value(value)
		}
		return out
	}
	packages := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{
		entry("no-var", "", "vars", "modern"),
		entry("no-console", "", "logs"),
		entry("complexity", "10", "size"),
		entry("no-debugger", "", "debug"),
	}}}
	exit := 0
	printed := wire.Result{Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(
		`{"rules":{"no-var":[2],"no-console":[1],"complexity":[2,20],"no-debugger":[0],"eqeqeq":[2,"always"]}}`)}}
	got := e.compare(compareRequest{
		ToolVersion: "10.16.0", Packages: packages,
		Own:     []wire.File{{Path: "apps/web/eslint.config.js"}},
		Printed: map[string][]wire.Result{"apps/web": {printed}},
	})
	var said []string
	for _, l := range got.Lines {
		said = append(said, l.Rule+" "+l.Verdict+" "+strconv.FormatBool(l.Looser != nil && *l.Looser))
	}
	want := []string{"vars covered false", "modern covered false", "logs weaker true", "size weaker true", " extra false"}
	if !slices.Equal(said, want) {
		b, _ := json.Marshal(got)
		t.Errorf("compare = %q, want %q: %s", said, want, b)
	}
	if len(got.Missing) != 1 || got.Missing[0].Rule != "debug" {
		t.Errorf("missing = %+v, want debug alone", got.Missing)
	}

	kept, blocks, missed := leaveOut(packages, []decision{
		{Rule: "vars"}, {Rule: "logs", Folders: []string{"apps/web/src/dev"}}, {Rule: "debug"}, {Rule: "size", Folders: []string{"apps"}},
	})
	var keys []string
	for _, k := range kept[0].Entries {
		keys = append(keys, k.Key)
	}
	// vars is left out and modern still needs no-var; debug and size take their entries with them.
	if !slices.Equal(keys, []string{"no-var", "no-console"}) {
		t.Errorf("kept = %q", keys)
	}
	if !slices.Equal(blocks, []offBlock{{Files: "apps/web/src/dev/**", Key: "no-console"}}) {
		t.Errorf("off blocks = %+v", blocks)
	}
	if len(missed) != 1 || missed[0].Rule != "vars" {
		t.Errorf("not_done = %+v, want vars alone", missed)
	}

	// One of two entries of a key is left out: the key stays on, and not_done says so.
	two := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{entry("eqeqeq", "", "strict"), entry("eqeqeq", "", "loose")}}}
	_, blocks, missed = leaveOut(two, []decision{{Rule: "strict", Folders: []string{"apps/web/src"}}})
	if len(blocks) != 0 || len(missed) != 1 || missed[0].Rule != "strict" {
		t.Errorf("two entries, one left out below: %+v %+v", blocks, missed)
	}
	// The same in a package below the root's: its rule holds, so the root's off object is not written over it.
	nested := []packageEntries{
		{Folder: "", Entries: []packageEntry{entry("eqeqeq", "", "strict")}},
		{Folder: "apps/web", Entries: []packageEntry{entry("eqeqeq", "", "loose")}},
	}
	_, blocks, missed = leaveOut(nested, []decision{{Rule: "strict", Folders: []string{"apps/web"}}})
	if len(blocks) != 0 || len(missed) != 1 || missed[0].Rule != "strict" {
		t.Errorf("a nested package still needs the key: %+v %+v", blocks, missed)
	}
	// A folder's name is not read as a glob.
	_, blocks, _ = leaveOut(packages, []decision{{Rule: "logs", Folders: []string{"apps/web/app/[id]"}}})
	if !slices.Equal(blocks, []offBlock{{Files: `apps/web/app/\[id\]/**`, Key: "no-console"}}) {
		t.Errorf("off blocks = %+v", blocks)
	}

	exempt := entry("no-debugger", "", "debug")
	exempt.Exempt = []string{"apps/web/scripts/**"}
	for _, c := range []struct {
		entry  packageEntry
		prints []string
		want   []string
		unread int
	}{
		// An option the rule book does not set, or a member it does not write, may loosen the rule.
		{entry("no-console", "", "logs"), []string{`[2,{"allow":["log"]}]`}, nil, 1},
		{packageEntry{PresetEntry: wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}, Options: wire.Value(`{"max":300}`)}}, []string{`[2,{"max":300,"skipComments":true}]`}, nil, 1},
		// The looser of the JavaScript and the TypeScript value is the answer.
		{entry("complexity", "10", "size"), []string{`[2,10]`, `[2,20]`}, []string{"size weaker"}, 0},
		// The file printed may be an exempt one.
		{exempt, []string{`[0]`}, nil, 1},
	} {
		var prints []wire.Result
		for _, rule := range c.prints {
			one := printed
			one.Stdout = &wire.Bytes{Data: []byte(`{"rules":{"` + c.entry.Key + `":` + rule + `}}`)}
			prints = append(prints, one)
		}
		got := e.compare(compareRequest{
			ToolVersion: "10.16.0",
			Packages:    []packageEntries{{Folder: "apps/web", Entries: []packageEntry{c.entry}}},
			Printed:     map[string][]wire.Result{"apps/web": prints},
		})
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+l.Verdict)
		}
		if !slices.Equal(said, c.want) || len(got.Unread) != c.unread || len(got.Missing) != 0 {
			t.Errorf("%s %q: compare = %q, want %q: %+v", c.entry.Key, c.prints, said, c.want, got)
		}
	}
}
