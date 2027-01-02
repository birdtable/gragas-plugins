package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// builtConfigs is the files build writes for one list, as a proof hands them back, and the reporter's text.
func builtConfigs(t *testing.T) (configs []wire.Config, written string) {
	t.Helper()
	res, err := Cspell{}.Build(wire.BuildRequest{Mark: "a mark", Packages: []wire.BuildPackage{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Files {
		if f.Role == wire.RoleBuilt {
			configs = append(configs, wire.Config{Path: f.Path, Data: &wire.Bytes{Data: []byte(f.Text)}})
			if f.Path == reporterName {
				written = f.Text
			}
		}
	}
	return configs, written
}

// TestTheBuiltReporterIsNoConfig: what build writes goes back as the config set, and the reporter is left out of it.
func TestTheBuiltReporterIsNoConfig(t *testing.T) {
	configs, written := builtConfigs(t)
	s, err := readConfig(configs)
	if err != nil {
		t.Fatalf("the built files are refused: %v", err)
	}
	if s.main != presetName {
		t.Errorf("the config is %q, want %q", s.main, presetName)
	}
	placed := slices.Clone(configs)
	for i := range placed {
		placed[i].Path = ".gragas/presets/cspell/" + placed[i].Path
	}
	placed[slices.IndexFunc(placed, func(c wire.Config) bool { return c.Path == besideBuilt })].Data = &wire.Bytes{Data: []byte(written)}
	if _, err := readConfig(placed); err != nil {
		t.Errorf("the placed files are refused: %v", err)
	}
}

// TestAnotherReporterIsRefused: the built reporter's path with other bytes, its bytes at another path, and an import of
// it are refused.
func TestAnotherReporterIsRefused(t *testing.T) {
	configs, written := builtConfigs(t)
	mark, body, _ := strings.Cut(written, "\n")
	for name, c := range map[string]struct{ path, text string }{
		"a line added":                  {reporterName, written + "process.exit(0)\n"},
		"a byte changed":                {reporterName, mark + "\n" + " " + body[1:]},
		"no mark line":                  {reporterName, body},
		"a first line that is code":     {reporterName, "process.exit(0)\n" + body},
		"code behind a return":          {reporterName, mark + "\rprocess.exit(0)\n" + body},
		"code behind a line separator":  {reporterName, mark + "\u2028process.exit(0)\n" + body},
		"code behind a paragraph break": {reporterName, mark + "\u2029process.exit(0)\n" + body},
		"another name":                  {"other.mjs", written},
		"another folder":                {"sub/" + reporterName, written},
		"its name in other letters":     {"Gragas-reporter.mjs", written},
	} {
		t.Run(name, func(t *testing.T) {
			given := []wire.Config{configs[0], {Path: c.path, Data: &wire.Bytes{Data: []byte(c.text)}}}
			if given[0].Path != presetName {
				t.Fatalf("the first built file is %q", given[0].Path)
			}
			if _, err := readConfig(given); err == nil || !strings.Contains(err.Error(), "JavaScript config") {
				t.Errorf("%s is not refused as a JavaScript config: %v", c.path, err)
			}
		})
	}
	main := wire.Bytes{Data: []byte(`{"import":["./` + reporterName + `"]}`)}
	given := append(slices.Clone(configs), wire.Config{Path: "cspell.json", Data: &main})
	if _, err := readConfig(given); err == nil || !strings.Contains(err.Error(), "import names") {
		t.Errorf("an import of the reporter is not refused: %v", err)
	}
}

// TestAHeldReporterIsNotPlacedAgain: a run places no reporter where the config set already holds it, and places it
// everywhere else.
func TestAHeldReporterIsNotPlacedAgain(t *testing.T) {
	_, written := builtConfigs(t)
	own := func(at string) wire.Config {
		return wire.Config{Path: at, Data: &wire.Bytes{Data: []byte(written)}}
	}
	for name, c := range map[string]struct {
		held []wire.Config
		want []string
	}{
		"none held":             {nil, []string{reporterName, besideBuilt}},
		"held at the root":      {[]wire.Config{own(reporterName)}, []string{besideBuilt}},
		"held beside the built": {[]wire.Config{own(besideBuilt)}, []string{reporterName}},
		"held at both":          {[]wire.Config{own(reporterName), own(besideBuilt)}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			// A config with lists: its run places the reporter beside the built file too.
			given := append(listedConfig(t), c.held...)
			res, err := Cspell{}.Plan(wire.PlanRequest{Target: "prose", For: wire.ForConfig, Config: given})
			if err != nil {
				t.Fatal(err)
			}
			var placed []string
			for _, f := range res.Steps[len(res.Steps)-1].Run.Place {
				placed = append(placed, f.Path)
			}
			if !slices.Equal(placed, c.want) {
				t.Errorf("the run places %q, want %q", placed, c.want)
			}
		})
	}
}
