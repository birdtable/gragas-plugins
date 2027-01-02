package main

import (
	"fmt"
	"path"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// placed is the built script and config as the engine hands them in.
func placed(t *testing.T, req wire.BuildRequest) []wire.Config {
	t.Helper()
	out, _ := build(t, req)
	var all []wire.Config
	for _, f := range out.Files {
		all = append(all, wire.Config{Path: ".gragas/presets/biome/" + f.Path, Data: &wire.Bytes{Data: []byte(f.Text)}})
	}
	return all
}

func TestEntriesReadWhatBuildWrote(t *testing.T) {
	e := entry("20")
	e.Exempt = []string{"**/*.test.ts"}
	tests := entry("30")
	tests.Files, tests.Severity = []string{"**/*.test.ts"}, wire.SeverityWarning
	for name, c := range map[string]struct {
		req  wire.BuildRequest
		want string
	}{
		"on":     {request(entry("20")), "true error 20"},
		"exempt": {request(e), "true error 20"},
		"none":   {request(), ""},
		// An entry for some files does not speak for the project.
		"a narrower warning": {request(entry("20"), tests), "true error 20"},
	} {
		got, err := Biome{}.Entries(wire.EntriesRequest{Target: target, Gathered: wire.Gathered{Config: placed(t, c.req)}})
		if err != nil {
			t.Fatal(err)
		}
		said := ""
		for _, e := range got.Entries {
			said += fmt.Sprintf("%v %s %s", e.On, e.Severity, e.Value)
		}
		if said != c.want {
			t.Errorf("%s: %q, want %q", name, said, c.want)
		}
	}
}

func TestARunPlacesTheConfigAndNamesEveryFixture(t *testing.T) {
	req := wire.PlanRequest{Target: target, For: wire.ForRun, Fixtures: []string{"a.ts"}, Gathered: wire.Gathered{Config: placed(t, request(entry("20")))}}
	got, err := Biome{}.Plan(req)
	if err != nil {
		t.Fatal(err)
	}
	run := got.Steps[0].Run
	want(t, fmt.Sprint(run.Place[0].Path, run.Argv), "rules.json[lint --config-path {scratch}/rules.json --error-on-warnings --reporter=json {scratch}/a.ts]")
	for _, bad := range []string{"../a.ts", "a*.ts", "a.TS", "a.md", "rules.json"} {
		req.Fixtures = []string{bad}
		if _, err := (Biome{}).Plan(req); err == nil {
			t.Errorf("%s: planned", bad)
		}
	}
	req.Fixtures = nil
	if _, err := (Biome{}).Plan(req); err == nil {
		t.Error("a run with no file was planned")
	}
	req.Fixtures = []string{"a.ts"}
	req.Config[0].Data = &wire.Bytes{Data: []byte("process.exit(0)\n")}
	if _, err := (Biome{}).Plan(req); err == nil {
		t.Error("an edited script was planned")
	}
}

func TestARunWritesOverNoConfig(t *testing.T) {
	set := placed(t, request(entry("20")))
	for name, c := range map[string]struct {
		dir    string
		places int
	}{
		"among the built files": {".gragas/presets/biome/", 1},
		"already laid down":     {"", 0},
	} {
		var config []wire.Config
		for _, f := range set {
			if path.Base(f.Path) == configName {
				f.Path = c.dir + configName
			}
			config = append(config, f)
		}
		got, err := Biome{}.Plan(wire.PlanRequest{Target: target, For: wire.ForRun, Fixtures: []string{"a.ts"}, Gathered: wire.Gathered{Config: config}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if run := got.Steps[len(got.Steps)-1].Run; len(run.Place) != c.places {
			t.Errorf("%s: %d files placed, want %d", name, len(run.Place), c.places)
		}
	}
}
