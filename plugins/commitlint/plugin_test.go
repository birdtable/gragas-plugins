package main

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func ran(exit int, stdout string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{}, Cut: &cut, Files: []wire.File{}}
}

func conf(text string) []wire.Config {
	return []wire.Config{{Path: configName, Data: &wire.Bytes{Data: []byte(text)}}}
}

const rules = `{"rules":{"type-empty":[2,"never"]}}`

func TestRules(t *testing.T) {
	if len(known) != 39 {
		t.Fatalf("want 39 rules, got %d", len(known))
	}
}

func TestPlan(t *testing.T) {
	got, err := Commitlint{}.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{Config: conf(rules), Have: []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: "message.txt", Data: wire.Bytes{Data: []byte("bad")}}}}}},
		For:      wire.ForRun, Target: "source", Round: 1, Fixtures: []string{"message.txt"},
	})
	if err != nil {
		t.Fatal(err)
	}
	run := got.Steps[0].Run
	if string(run.Stdin.Data) != "bad" || run.Place[0].Path != formatterName || !bytes.Equal(run.Place[0].Data.Data, formatter) {
		t.Fatalf("got %+v", run)
	}
}

func TestConfigRefused(t *testing.T) {
	for _, c := range []string{
		`{"extends":["x"],"rules":{"a":[2]}}`, `{"plugins":["x"],"rules":{"a":[2]}}`,
		`{"formatter":"x","rules":{"a":[2]}}`, `{"rules":{}}`, `{}`, `[]`,
	} {
		if checkConfig(conf(c)) == nil {
			t.Errorf("%s was not refused", c)
		}
	}
}

func TestEntries(t *testing.T) {
	got, err := Commitlint{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(rules), Have: []wire.Result{ran(0, rules)}}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	on := 0
	for _, e := range got.Entries {
		if e.On {
			on++
		}
	}
	if len(got.Entries) != 39 || on != 1 {
		t.Fatalf("got %d entries, %d on", len(got.Entries), on)
	}
}

func TestFindings(t *testing.T) {
	const bad = `{"valid":false,"results":[{"errors":[{"level":2,"name":"type-empty","message":"m"}],"warnings":[]}]}`
	for name, c := range map[string]struct {
		exit  int
		out   string
		ran   bool
		count int
	}{
		"planted":     {1, bad, true, 1},
		"clean":       {0, `{"valid":true,"results":[{"errors":[],"warnings":[]}]}`, true, 0},
		"text report": {1, "x   type may not be empty [type-empty]", false, 0},
		"silent":      {0, "", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Commitlint{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Config: conf(rules), Have: []wire.Result{ran(c.exit, c.out)}}, Fixtures: []string{"message.txt"}})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || len(got.Findings) != c.count {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// codeConfigs are the files cosmiconfig reads for its own settings in the working folder on every call, --config or
// not, and runs or follows: its metaSearchPlaces, by file name. The list is that of cosmiconfig 9.0.x, so a new
// cosmiconfig means reading metaSearchPlaces and getUserDefinedOptionsFromMetaConfig again.
var codeConfigs = []any{"package.json", "package.yaml", "config.json", "config.yaml", "config.yml", "config.js", "config.ts", "config.cjs", "config.mjs"}

func TestManifestCode(t *testing.T) {
	var m map[string]any
	readJSON(t, "3.0.0/manifest.json", &m)
	if got := m["code_configs"]; !reflect.DeepEqual(got, codeConfigs) {
		t.Errorf("manifest.json code_configs is %v, want %v", got, codeConfigs)
	}
	if got := m["config_loads_code"]; got != true {
		t.Errorf("manifest.json config_loads_code is %v, want true", got)
	}
}

// TestLockedCosmiconfig holds the install lock to the cosmiconfig that codeConfigs was read from.
func TestLockedCosmiconfig(t *testing.T) {
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
		} `json:"packages"`
	}
	readJSON(t, "../../tools/commitlint/package-lock.json", &lock)
	found := false
	for path, p := range lock.Packages {
		if !strings.HasSuffix(path, "node_modules/cosmiconfig") {
			continue
		}
		found = true
		if !strings.HasPrefix(p.Version, "9.0.") {
			t.Errorf("the lock holds cosmiconfig %s: read getUserDefinedOptionsFromMetaConfig again, and set code_configs by what it reads", p.Version)
		}
	}
	if !found {
		t.Fatal("the lock holds no cosmiconfig")
	}
}

func readJSON(t *testing.T, file string, into any) {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatal(err)
	}
}
