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
}
