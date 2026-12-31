package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAConfigBelowTheRootAsksFromTheRoot: a config below the root is sent with its path from the root, so the globs
// of its bases are paths from there too. A base is asked for by both names tsc tries, in its order, in the config's
// folder or out of it, and a base above the root is nowhere.
func TestAConfigBelowTheRootAsksFromTheRoot(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	const config = "packages/a/tsconfig.json"
	exit := 0
	for name, c := range map[string]struct {
		extends string
		globs   []string
		refused string
	}{
		"the built file of the root": {extends: "../../.gragas/presets/tsc/tsconfig.json", globs: []string{".gragas/presets/tsc/tsconfig.json"}},
		"a base at the root":         {extends: "../../tsconfig.base", globs: []string{"tsconfig.base", "tsconfig.base.json"}},
		"a base at the root in full": {extends: "../../tsconfig.base.json", globs: []string{"tsconfig.base.json"}},
		"a base beside the config":   {extends: "./base", globs: []string{"packages/a/base", "packages/a/base.json"}},
		"a base above the root": {extends: "../../../base.json",
			refused: `it extends "../../../base.json", which is outside the project, and nothing there is read`},
	} {
		req := wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "6.0.3", Config: []wire.Config{cfg(config, `{"extends":"`+c.extends+`"}`)}},
			For:      wire.ForConfig, Target: "source",
		}
		plan, err := m.Plan(req)
		if c.refused != "" {
			if err == nil || !strings.HasSuffix(err.(*wire.Error).Message, c.refused) {
				t.Errorf("%s: %v, want it to end %q", name, err, c.refused)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var globs []string
		for i, s := range plan.Steps {
			if s.Read.Names {
				if !strings.HasPrefix(s.Read.Glob, "packages/a/") {
					t.Errorf("%s: names asked by %q", name, s.Read.Glob)
				}
				req.Have = append(req.Have, wire.Result{Step: i, Kind: wire.KindRead})
				continue
			}
			globs = append(globs, s.Read.Glob)
			last := c.globs[len(c.globs)-1]
			files := []wire.File{}
			if s.Read.Glob == last {
				files = []wire.File{{Path: last, Data: wire.Bytes{Data: []byte(`{}`)}}}
			}
			req.Have = append(req.Have, wire.Result{Step: i, Kind: wire.KindRead, Files: files})
		}
		if !slices.Equal(globs, c.globs) {
			t.Errorf("%s: globs %q, want %q", name, globs, c.globs)
			continue
		}
		req.Round = 1
		run, err := m.Plan(req)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(run.Steps) == 0 || run.Steps[0].Run == nil || !slices.Contains(run.Steps[0].Run.Argv, "{scratch}/packages/a/"+readConfig) {
			t.Fatalf("%s: the run is not of the config's folder: %+v", name, run.Steps)
		}
		req.Have = append(req.Have, wire.Result{Round: 1, Kind: wire.KindRun, Exit: &exit, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(`{"compilerOptions":{"noImplicitReturns":true}}`)}})
		entries, err := m.Entries(wire.EntriesRequest{Gathered: req.Gathered, Target: "source"})
		if err != nil || len(entries.Entries) == 0 {
			t.Errorf("%s: entries %+v, %v", name, entries, err)
		}
	}
}

// TestAHeldJSONIsNotTakenBeforeTheBareName: one base is spelled with .json by the config and without it further down the
// chain. tsc tries the name as written first, so it is asked for before the held .json is taken.
func TestAHeldJSONIsNotTakenBeforeTheBareName(t *testing.T) {
	m, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ config, up, dir string }{
		"outside the config's folder": {config: "packages/a/tsconfig.json", up: "../../", dir: ""},
		"inside the config's folder":  {config: "packages/a/tsconfig.json", up: "./", dir: "packages/a/"},
	} {
		held := map[string]string{c.dir + "base.json": `{}`, c.dir + "mid.json": `{"extends":"./base"}`}
		req := wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "6.0.3", Config: []wire.Config{cfg(c.config, `{"extends":["`+c.up+`base.json","`+c.up+`mid.json"]}`)}},
			For:      wire.ForConfig, Target: "source",
		}
		var rounds [][]string
		for req.Round = 0; req.Round < 3; req.Round++ {
			plan, err := m.Plan(req)
			if err != nil {
				t.Fatalf("%s, round %d: %v", name, req.Round, err)
			}
			if plan.Steps[0].Run != nil {
				break
			}
			var globs []string
			for i, s := range plan.Steps {
				globs = append(globs, s.Read.Glob)
				files := []wire.File{}
				if text, ok := held[s.Read.Glob]; ok {
					files = []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(text)}}}
				}
				req.Have = append(req.Have, wire.Result{Round: req.Round, Step: i, Kind: wire.KindRead, Files: files})
			}
			rounds = append(rounds, globs)
		}
		if len(rounds) != 2 || !slices.Equal(rounds[1], []string{c.dir + "base"}) {
			t.Errorf("%s: rounds %q, want the second to ask for %q", name, rounds, c.dir+"base")
		}
	}
}

// TestAChainWithTheJSONNameWrittenOutNeedsNoMoreRounds: a base spelled with .json everywhere is held after one round,
// and the run follows.
func TestAChainWithTheJSONNameWrittenOutNeedsNoMoreRounds(t *testing.T) {
	held := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{
		{Path: "base.json", Data: wire.Bytes{Data: []byte(`{}`)}},
		{Path: "mid.json", Data: wire.Bytes{Data: []byte(`{"extends":"./base.json"}`)}},
	}}}
	config := cfg("packages/a/tsconfig.json", `{"extends":["../../base.json","../../mid.json"]}`)
	if steps, err := closure(config, 1, held); err != nil || len(steps) != 0 {
		t.Fatalf("steps = %+v, %v", steps, err)
	}
}
