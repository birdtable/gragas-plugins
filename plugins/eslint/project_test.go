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

	kept, blocks, missed := leaveOut(packages, []wire.RuleLeftOut{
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
	if !slices.Equal(blocks, []offBlock{{Package: "apps/web", Files: "apps/web/src/dev/**", Key: "no-console"}}) {
		t.Errorf("off blocks = %+v", blocks)
	}
	if len(missed) != 1 || missed[0].Rule != "vars" {
		t.Errorf("not_done = %+v, want vars alone", missed)
	}

	// One of two entries of a key is left out: the key stays on, and not_done says so.
	two := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{entry("eqeqeq", "", "strict"), entry("eqeqeq", "", "loose")}}}
	_, blocks, missed = leaveOut(two, []wire.RuleLeftOut{{Rule: "strict", Folders: []string{"apps/web/src"}}})
	if len(blocks) != 0 || len(missed) != 1 || missed[0].Rule != "strict" {
		t.Errorf("two entries, one left out below: %+v %+v", blocks, missed)
	}
	// A package below the root's does not hold the root's rule, so leaving it out there asks for nothing.
	nested := []packageEntries{
		{Folder: "", Entries: []packageEntry{entry("eqeqeq", "", "strict")}},
		{Folder: "apps/web", Entries: []packageEntry{entry("eqeqeq", "", "loose")}},
	}
	_, blocks, missed = leaveOut(nested, []wire.RuleLeftOut{{Rule: "strict", Folders: []string{"apps/web"}}})
	if len(blocks) != 0 || len(missed) != 0 {
		t.Errorf("the root's rule below a package of its own: %+v %+v", blocks, missed)
	}
	// A folder's name is not read as a glob.
	_, blocks, _ = leaveOut(packages, []wire.RuleLeftOut{{Rule: "logs", Folders: []string{"apps/web/app/[id]"}}})
	if !slices.Equal(blocks, []offBlock{{Package: "apps/web", Files: `apps/web/app/\[id\]/**`, Key: "no-console"}}) {
		t.Errorf("off blocks = %+v", blocks)
	}

	exempt := entry("no-debugger", "", "debug")
	exempt.Exempt = []string{"apps/web/scripts/**"}
	exemptAll := entry("no-debugger", "", "debug")
	exemptAll.Exempt = []string{"apps/web/**"}
	for _, c := range []struct {
		entry  packageEntry
		prints []string
		want   []string
		unread int
	}{
		// An option the rule book does not set, or a member it does not write, may loosen the rule.
		{entry("no-console", "", "logs"), []string{`[2,{"allow":["log"]}]`}, []string{"logs weaker"}, 0},
		{packageEntry{PresetEntry: wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}, Options: wire.Value(`{"max":300}`)}}, []string{`[2,{"max":300,"skipComments":true}]`}, []string{"logs weaker"}, 0},
		// The looser of the JavaScript and the TypeScript value is the answer.
		{entry("complexity", "10", "size"), []string{`[2,10]`, `[2,20]`}, []string{"size weaker"}, 0},
		// A probed file outside the exempt ones shows it off; where each probe is exempt, nothing is known.
		{exempt, []string{`[0]`}, []string{"debug weaker"}, 0},
		{exemptAll, []string{`[0]`}, nil, 1},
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
		}).handed()
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+l.Verdict)
		}
		if !slices.Equal(said, c.want) || len(got.Unread) != c.unread || len(got.Missing) != 0 {
			t.Errorf("%s %q: compare = %q, want %q: %+v", c.entry.Key, c.prints, said, c.want, got)
		}
	}

	// Our own file's print fills in the defaults, a ban the project wrote without our mark is found item by item, and a
	// folder the config names that holds less gives a line.
	print := func(rules string) []wire.Result {
		one := printed
		one.Stdout = &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}
		return []wire.Result{one}
	}
	ban := entry("no-restricted-syntax:with", "", "with")
	ban.Options = wire.Value(`{"selector":"WithStatement","message":"no"}`)
	filledIn := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{entry("no-console", "", "logs"), ban}}}
	const ourRules = `{"no-console":[2,{"allow":[]}],"no-restricted-syntax":[2,{"selector":"WithStatement","message":"[with/with] no"}]}`
	ofConfig := []wire.Config{{Path: "eslint.config.js", Data: &wire.Bytes{Data: []byte(`export default [{ files: ["apps/web/src/dev/**"] }];`)}}}
	for name, c := range map[string]struct {
		rules, dev      string
		want            []string
		missing, unread int
	}{
		"untouched":       {ourRules, ourRules, []string{"logs covered", "with covered"}, 0, 0},
		"another default": {`{"no-console":[2,{"allow":["log"]}],"no-restricted-syntax":[2,"WithStatement"]}`, "", []string{"logs weaker"}, 0, 1},
		"an item more":    {`{"no-console":[2,{"allow":[]}],"no-restricted-syntax":[2,"WithStatement","ForInStatement"]}`, ourRules, []string{"logs covered", "with covered", " extra"}, 0, 0},
		"an item less":    {`{"no-console":[2,{"allow":[]}],"no-restricted-syntax":[2,"ForInStatement"]}`, ourRules, []string{"logs covered", " extra"}, 1, 0},
		"a folder looser": {ourRules, `{"no-console":[0]}`, []string{"logs weaker", "with weaker"}, 0, 0},
	} {
		prints := map[string][]wire.Result{"apps/web": print(c.rules)}
		if c.dev != "" {
			prints["apps/web/src/dev"] = print(c.dev)
		}
		got := e.compare(compareRequest{
			ToolVersion: "10.16.0", Config: ofConfig, Packages: filledIn,
			Printed: prints, Placed: map[string][]wire.Result{"apps/web": print(ourRules)},
		}).handed()
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+l.Verdict)
		}
		if !slices.Equal(said, c.want) || len(got.Missing) != c.missing || len(got.Unread) != c.unread {
			t.Errorf("%s: compare = %q, want %q: %+v", name, said, c.want, got)
		}
	}
}
