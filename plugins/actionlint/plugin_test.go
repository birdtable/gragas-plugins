package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func ran(exit int, stdout string) []wire.Result {
	cut := false
	return []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{}, Cut: &cut, Files: []wire.File{}}}
}

func conf(text string) []wire.Config {
	return []wire.Config{{Path: placedName, Data: &wire.Bytes{Data: []byte(text)}}}
}

func TestKindsAreSorted(t *testing.T) {
	if !slices.IsSorted(kinds) || len(kinds) != 18 {
		t.Fatalf("want 18 sorted kinds, got %d", len(kinds))
	}
}

func TestEntries(t *testing.T) {
	cfg := conf("paths:\n  '**':\n    ignore: [unknown]\n")
	got, err := Actionlint{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Scratch: "/s", Config: cfg, Have: ran(0, "")}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range got.Entries {
		if e.On == slices.Contains(external, e.Key) || string(e.Value) != `{"ignore":["**: unknown"]}` {
			t.Fatalf("got %+v", e)
		}
	}
}

func TestConfigRefused(t *testing.T) {
	if _, _, err := readConfig(conf("other: 1\n")); err == nil {
		t.Error("an unknown key was not refused")
	}
}

func TestFindings(t *testing.T) {
	const row = ".github/workflows/a.yml:5:3: m [expression]\n"
	for name, c := range map[string]struct {
		exit  int
		out   string
		ran   bool
		count int
	}{
		"planted":                {1, row, true, 1},
		"planted, a whole path":  {1, "/s/" + row, true, 1},
		"clean":                  {0, "", true, 0},
		"failure":                {3, "", false, 0},
		"another file":           {1, "b.yml:5:3: m [expression]\n", false, 0},
		"no kind":                {1, ".github/workflows/a.yml:5:3: m\n", false, 0},
		"a message of two lines": {1, ".github/workflows/a.yml:5:3: m\nrest [expression]\n", false, 0},
		"one line read, one not": {1, row + "rest\n", false, 0},
		"problems and exit 0":    {0, row, false, 0},
		"exit 1 and no problem":  {1, "", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Actionlint{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/s", Have: ran(c.exit, c.out)}, Fixtures: []string{".github/workflows/a.yml"}})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || len(got.Findings) != c.count {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

// TestAPathWithAColon: the path is the file's, however many colons it holds and whatever message follows.
func TestAPathWithAColon(t *testing.T) {
	const short, long = "a.yml", "a.yml:1:2: x.yml"
	got, ok := read(long+":5:3: found a: b [c] [glob]", "/s", []string{short, long})
	if !ok || got != (problem{message: "found a: b [c]", path: long, line: 5, column: 3, kind: "glob"}) {
		t.Fatalf("got %+v, %v", got, ok)
	}
}

// TestManifestCodeConfigs: actionlint reads its config as data, so the manifest names no code config.
func TestManifestCodeConfigs(t *testing.T) {
	b, err := os.ReadFile("3.0.0/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		CodeConfigs json.RawMessage `json:"code_configs"`
		LoadsCode   json.RawMessage `json:"config_loads_code"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if string(m.CodeConfigs) != "[]" {
		t.Errorf("manifest.json code_configs is %q, want []", m.CodeConfigs)
	}
	if string(m.LoadsCode) != "false" {
		t.Errorf("manifest.json config_loads_code is %q, want false", m.LoadsCode)
	}
}

// TestShownSettings: the runner labels and the config variables change what two kinds report, so those two entries
// show them. An empty list of variables allows none, which is not the same as no list.
func TestShownSettings(t *testing.T) {
	for _, c := range []struct{ config, label, expression string }{
		{"self-hosted-runner:\n  labels: [gpu]\nconfig-variables: [REGION]\n", `{"ignore":[],"labels":["gpu"]}`, `{"ignore":[],"config_variables":["REGION"]}`},
		{"config-variables: []\n", `{"ignore":[]}`, `{"ignore":[],"config_variables":[]}`},
		{"config-variables: null\n", `{"ignore":[]}`, `{"ignore":[]}`},
	} {
		got, err := Actionlint{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Scratch: "/s", Config: conf(c.config), Have: ran(0, "")}, Target: "source"})
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]string{}
		for _, e := range got.Entries {
			values[e.Key] = string(e.Value)
		}
		if values["runner-label"] != c.label || values["expression"] != c.expression || values["glob"] != `{"ignore":[]}` {
			t.Errorf("%q: runner-label %s, expression %s, glob %s", c.config, values["runner-label"], values["expression"], values["glob"])
		}
	}
}

// TestTheConfigByItsBaseName: gragas hands a plugin a project's config by its base name, so a plan names that file
// and the entries read it.
func TestTheConfigByItsBaseName(t *testing.T) {
	for _, name := range []string{"actionlint.yaml", "actionlint.yml"} {
		cfg := []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte("paths:\n  '**':\n    ignore: [unknown]\n")}}}
		g := wire.Gathered{Scratch: "/s", Config: cfg, Have: ran(0, "")}
		plan, err := Actionlint{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Scratch: "/s", Config: cfg}, For: wire.ForConfig, Target: "source"})
		if err != nil {
			t.Errorf("%s: plan: %v", name, err)
		} else if argv := plan.Steps[0].Run.Argv; !slices.Contains(argv, "{scratch}/"+name) {
			t.Errorf("%s: plan does not name it: %v", name, argv)
		}
		got, err := Actionlint{}.Entries(wire.EntriesRequest{Gathered: g, Target: "source"})
		if err != nil {
			t.Errorf("%s: entries: %v", name, err)
		} else if string(got.Entries[0].Value) != `{"ignore":["**: unknown"]}` {
			t.Errorf("%s: entries show %s", name, got.Entries[0].Value)
		}
	}
}
