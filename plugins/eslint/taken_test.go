package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAProjectThatTookTheLineIsStillRead: once a project's config imports the built file, the read for its entries
// reads that file and then prints. The built file it cannot read, or that reaches further, is said by name, and a
// findings plan is refused as before. A config read asks for another file the config imports by its path.
func TestAProjectThatTookTheLineIsStillRead(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	config := func(spec string) []wire.Config {
		return []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte("import preset from \"" + spec + "\";\n\nexport default [...preset];\n")}}}
	}
	plan := func(spec string, purpose wire.For) (wire.PlanResponse, error) {
		return p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config(spec), Have: []wire.Result{}}, For: purpose, Target: "source"})
	}

	got, err := plan(builtTarget, wire.ForConfig)
	if err != nil {
		t.Fatal(err)
	}
	glob := strings.TrimPrefix(builtTarget, "./")
	if len(got.Steps) != 1 || got.Steps[0].Read == nil || got.Steps[0].Read.Glob != glob || got.Final {
		t.Fatalf("plan = %+v", got)
	}
	prints, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config(builtTarget), Have: []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: glob, Data: wire.Bytes{Data: []byte("export default [];\n")}}}}}}, For: wire.ForConfig, Target: "source", Round: 1})
	if err != nil || len(prints.Steps) < 2 || prints.Steps[0].Run == nil || !prints.Final {
		t.Fatalf("the prints: %+v, %v", prints, err)
	}
	for name, c := range map[string]struct {
		spec    string
		purpose wire.For
		say     string
	}{
		"a findings run":       {builtTarget, wire.ForRun, "reaches beyond its one file"},
		"the built file above": {"../" + builtTarget[2:], wire.ForConfig, "above its folder"},
	} {
		if _, err := plan(c.spec, c.purpose); err == nil || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: %v, want %q", name, err, c.say)
		}
	}

	if other, err := plan("./shared.mjs", wire.ForConfig); err != nil || len(other.Steps) == 0 || other.Steps[0].Read == nil || other.Steps[0].Read.Glob != "shared.mjs" {
		t.Errorf("another relative import: %+v, %v", other, err)
	}

	print := wire.Bytes{Data: []byte(`{"rules":{"no-var":[2]}}`)}
	entries := func(built ...string) (wire.EntriesResponse, error) {
		read := wire.Result{Kind: wire.KindRead, Files: []wire.File{}}
		for _, text := range built {
			read.Files = append(read.Files, wire.File{Path: glob, Data: wire.Bytes{Data: []byte(text)}})
		}
		zero := 0
		run := wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &print}
		have := []wire.Result{read}
		for range prints.Steps {
			have = append(have, run)
		}
		return p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config(builtTarget), Have: have}, Target: "source"})
	}
	if out, err := entries("export default [];\n"); err != nil || len(out.Entries) == 0 {
		t.Errorf("entries = %+v, %v", out, err)
	}
	if _, err := entries(); err == nil || !strings.Contains(err.Error(), "add it to git") {
		t.Errorf("a built file git does not track: %v", err)
	}
	if _, err := entries("import more from \"./more.mjs\";\n"); err == nil || !strings.Contains(err.Error(), "./more.mjs") {
		t.Errorf("a built file that imports a file beside it: %v", err)
	}
}

// TestTheFoldersOfTheBuiltFileArePrinted: the folders the built file names and the project's config does not are
// printed in a second round; a rule it holds for an inner package alone has its entry there, and the project's own line
// that switches it off there is seen. Folders past the rounds are named.
func TestTheFoldersOfTheBuiltFileArePrinted(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	config := []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte("import preset from \"" + builtTarget + "\";\n\nexport default [...preset];\n")}}}
	// read runs the plan's rounds over a built file of the folders, and the entries call; each print holds what said
	// gives for its probe.
	read := func(said func(probe string) string, folders ...string) []wire.Entry {
		built := "export default [\n"
		for _, f := range folders {
			built += "  { \"files\": [\"" + f + "/**\"] },\n"
		}
		built += "];\n"
		var have []wire.Result
		for round := range rounds {
			plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
			if err != nil {
				t.Fatal(err)
			}
			if len(plan.Steps) > stepsInARound || (len(plan.Steps) == 0 && !plan.Final) {
				t.Fatalf("round %d: %d steps, final %v", round, len(plan.Steps), plan.Final)
			}
			for _, s := range plan.Steps {
				if s.Read != nil {
					have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}})
					continue
				}
				zero := 0
				have = append(have, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":{` + said(s.Run.Place[0].Path) + `}}`)}})
			}
			if plan.Final {
				break
			}
			if round == rounds-1 {
				t.Fatal("the last round is not final")
			}
		}
		out, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, Target: "source"})
		if err != nil {
			t.Fatal(err)
		}
		return out.Entries
	}
	options := func(entries []wire.Entry, key string) string {
		for _, e := range entries {
			if e.Key == key && e.On {
				return string(e.Options)
			}
		}
		return "no entry"
	}

	inner := func(probe string) string {
		if strings.HasPrefix(probe, "packages/a/") {
			return `"no-var":[2],"no-eval":[2]`
		}
		return `"no-var":[2]`
	}
	got := read(inner, "packages", "packages/a")
	if o := options(got, "no-eval"); !strings.Contains(o, `"scope.onlyFor":["packages/a/"]`) {
		t.Errorf("a rule of the inner package alone: %s", o)
	}
	off := read(func(string) string { return `"no-var":[2]` }, "packages", "packages/a")
	if o := options(off, "no-eval"); o != "no entry" {
		t.Errorf("switched off there by the project: %s", o)
	}

	var many []string
	for i := range 30 {
		many = append(many, fmt.Sprintf("p%02d", i))
	}
	got = read(inner, many...)
	if o := options(got, notLookedAtKey); !strings.Contains(o, "not printed: p29/") || strings.Contains(o, "not printed: p00/") {
		t.Errorf("folders past the rounds: %s", o)
	}
}
