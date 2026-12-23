package main

import (
	"slices"
	"strings"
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

// subpaths is an issue type from 6.45.0 on, so an older release has no such entry.
func TestEntriesLeaveSubpathsOutBefore645(t *testing.T) {
	for version, want := range map[string]bool{"6.44.1": false, "6.56.0": true} {
		g := gathered([]wire.Config{conf("knip.json", own)}, ran(0, clean, "", false))
		g.ToolVersion = version
		got, err := Knip{}.Entries(wire.EntriesRequest{Gathered: g, Target: "source"})
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		if has := slices.ContainsFunc(got.Entries, func(e wire.Entry) bool { return e.Key == "subpaths" }); has != want {
			t.Errorf("%s: a subpaths entry is %v, want %v", version, has, want)
		}
	}
}

// manifestRead is what the read of package.json gathered: the project's tracked file, or no file.
func manifestRead(text ...string) wire.Result {
	files := []wire.File{}
	for _, t := range text {
		files = append(files, wire.File{Path: "package.json", Data: wire.Bytes{Data: []byte(t)}})
	}
	return wire.Result{Kind: wire.KindRead, Files: files}
}

// A config read reads the project's package.json first, which places the tracked file in the folder, and no later step
// can place that path. So the run is planned in the next round: beside the file the read gave, once it holds no knip
// member, and beside a probe where it gave none.
func TestConfigReadRunsBesideTheProjectsPackageJSON(t *testing.T) {
	cfg := []wire.Config{conf("knip.json", own)}
	first, err := Knip{}.Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	if first.Final || len(first.Steps) != 1 || first.Steps[0].Read == nil || first.Steps[0].Read.Glob != "package.json" {
		t.Fatalf("round 0 is %+v, want the read of package.json alone, not final", first)
	}
	for name, c := range map[string]struct {
		read    wire.Result
		placed  []string
		refused bool
	}{
		"a tracked package.json": {read: manifestRead(`{"name":"a"}`)},
		"a knip member":          {read: manifestRead(weakening), refused: true},
		"not one object":         {read: manifestRead("[]"), refused: true},
		"none at all":            {read: manifestRead(), placed: []string{"package.json"}},
	} {
		resp, err := Knip{}.Plan(wire.PlanRequest{Gathered: gathered(cfg, c.read), For: wire.ForConfig, Target: "source", Round: 1})
		if c.refused {
			if err == nil {
				t.Errorf("%s: planned %+v, want a refusal", name, resp)
			}
			continue
		}
		if err != nil || !resp.Final || len(resp.Steps) != 1 || resp.Steps[0].Run == nil {
			t.Errorf("%s: %+v, %v, want one final run", name, resp, err)
			continue
		}
		var placed []string
		for _, f := range resp.Steps[0].Run.Place {
			placed = append(placed, f.Path)
		}
		if !slices.Equal(placed, c.placed) {
			t.Errorf("%s: the run places %v, want %v", name, placed, c.placed)
		}
	}
	if _, err := (Knip{}).Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "source", Round: 1}); err == nil {
		t.Error("round 1 with no read gathered is planned")
	}
}

// The plan collects the run's package.json for a proof, and no run of knip takes a .gitignore into account.
func TestPlanHoldsWhatKnipReads(t *testing.T) {
	cfg := []wire.Config{conf("knip.json", own)}
	for _, for_ := range []wire.For{wire.ForConfig, wire.ForRun} {
		req := wire.PlanRequest{Gathered: gathered(cfg), For: for_, Target: "source", Fixtures: []string{"src/index.ts"}}
		if for_ == wire.ForConfig {
			req.Gathered, req.Round = gathered(cfg, manifestRead()), 1
		}
		resp, err := Knip{}.Plan(req)
		if err != nil {
			t.Fatal(err)
		}
		run := resp.Steps[len(resp.Steps)-1].Run
		if !slices.Contains(run.Argv, "--no-gitignore") || !slices.Contains(run.Argv, "--no-suppressions") {
			t.Errorf("%s: argv %v", for_, run.Argv)
		}
		if for_ == wire.ForRun && !slices.Equal(run.Collect, []string{"package.json"}) {
			t.Errorf("the run collects %v", run.Collect)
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

// knip exits 1 for an issue, so an exit 1 with a report that lists none failed for another reason, and is never
// read as clean.
func TestExitOneWithNoIssueDidNotRun(t *testing.T) {
	cfg := []wire.Config{conf("knip.json", own)}
	got, err := Knip{}.Findings(wire.FindingsRequest{Gathered: gathered(cfg, held(wire.KindRead, probe), ran(1, `{"issues":[]}`, "hints are errors\nmore\n", false)), Fixtures: []string{"src/index.ts"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran || !strings.Contains(got.Why, "hints are errors") || strings.Contains(got.Why, "more") {
		t.Errorf("ran %v (%s), want not run, with the first line of stderr", got.Ran, got.Why)
	}
}

// knip does not look below .yarn, so a source file there with no issue was not shown to be read.
func TestSourceBelowYarnIsNotReadByItself(t *testing.T) {
	for f, want := range map[string]bool{".yarn/patches/a.ts": false, "a/.yarn/b.js": false, "src/yarn/b.js": true} {
		if got := readsByItself(f); got != want {
			t.Errorf("%s: %v, want %v", f, got, want)
		}
	}
}
