package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// weakening is a package.json whose knip member knip merges under the config the run names.
const weakening = `{"name":"a","knip":{"exclude":["files","exports"],"ignore":["**"]}}`

func held(kind wire.Kind, text string) wire.Result {
	r := ran(0, clean, "", false)
	r.Kind = kind
	r.Files = []wire.File{{Path: "package.json", Data: wire.Bytes{Data: []byte(text)}}}
	return r
}

// A knip member of package.json is refused by name, from the project's file and from the one the run read.
func TestPackageJSONKnipMemberIsRefused(t *testing.T) {
	cfg := []wire.Config{conf("knip.json", own)}
	for name, c := range map[string]struct {
		text    string
		refused bool
	}{"a knip member": {weakening, true}, "not one object": {"[]", true}, "none": {probe, false}} {
		_, err := Knip{}.Entries(wire.EntriesRequest{Gathered: gathered(cfg, held(wire.KindRead, c.text), ran(0, clean, "", false)), Target: "source"})
		if (err != nil) != c.refused {
			t.Errorf("%s: entries answered %v", name, err)
		}
		_, err = Knip{}.Findings(wire.FindingsRequest{Gathered: gathered(cfg, held(wire.KindRun, c.text)), Fixtures: []string{"package.json"}})
		if (err != nil) != c.refused {
			t.Errorf("%s: findings answered %v", name, err)
		}
	}
}

// The plan reads the project's package.json for a config read and collects the run's for a proof, and no run of knip
// takes a .gitignore into account.
func TestPlanHoldsWhatKnipReads(t *testing.T) {
	cfg := []wire.Config{conf("knip.json", own)}
	for _, for_ := range []wire.For{wire.ForConfig, wire.ForRun} {
		resp, err := Knip{}.Plan(wire.PlanRequest{Gathered: gathered(cfg), For: for_, Target: "source", Fixtures: []string{"src/index.ts"}})
		if err != nil {
			t.Fatal(err)
		}
		run := resp.Steps[len(resp.Steps)-1].Run
		if !slices.Contains(run.Argv, "--no-gitignore") || !slices.Contains(run.Argv, "--no-suppressions") {
			t.Errorf("%s: argv %v", for_, run.Argv)
		}
		switch for_ {
		case wire.ForConfig:
			if len(resp.Steps) != 2 || resp.Steps[0].Read == nil || resp.Steps[0].Read.Glob != "package.json" {
				t.Errorf("the config plan does not read package.json: %+v", resp.Steps)
			}
		default:
			if !slices.Equal(run.Collect, []string{"package.json"}) {
				t.Errorf("the run collects %v", run.Collect)
			}
		}
	}
	for _, f := range []string{".gitignore", "src/.GitIgnore"} {
		if _, err := (Knip{}).Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForRun, Target: "source", Fixtures: []string{f}}); err == nil {
			t.Errorf("the fixture %s is taken", f)
		}
	}
}

// An entry pattern that makes every file an entry leaves no file or export to report: it is refused.
func TestEntryOfEverythingIsRefused(t *testing.T) {
	for text, refused := range map[string]bool{
		`{"entry":["**/*"]}`: true, `{"entry":["**/*.ts!"]}`: true, `{"entry":["**/*.{js,ts}"]}`: true,
		`{"workspaces":{"web":{"entry":["**"]}}}`:                              true,
		`{"entry":["src/index.ts","**/*.config.js","*.ts","scripts/**/*.ts"]}`: false,
	} {
		if _, err := readConfig([]wire.Config{conf("knip.json", text)}); (err != nil) != refused {
			t.Errorf("%s: %v", text, err)
		}
	}
}
