package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAProjectThatTookTheLineIsStillRead: once a project's config imports the built file, the read for its entries
// reads that file and then prints. The built file it cannot read, or that reaches further, is said by name, and a
// findings plan, or any other relative import, is refused as before.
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
	if len(got.Steps) < 3 || got.Steps[0].Read == nil || got.Steps[0].Read.Glob != glob || got.Steps[1].Run == nil || !got.Final {
		t.Fatalf("plan = %+v", got)
	}
	for name, c := range map[string]struct {
		spec    string
		purpose wire.For
		say     string
	}{
		"a findings run":          {builtTarget, wire.ForRun, "reaches beyond its one file"},
		"another relative import": {"./shared.mjs", wire.ForConfig, "reaches beyond its one file"},
		"the built file above":    {"../" + builtTarget[2:], wire.ForConfig, "above its folder"},
	} {
		if _, err := plan(c.spec, c.purpose); err == nil || !strings.Contains(err.Error(), c.say) {
			t.Errorf("%s: %v, want %q", name, err, c.say)
		}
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
		for range got.Steps[1:] {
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
