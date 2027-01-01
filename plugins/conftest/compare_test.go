package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestCompareSaysWhatKeepsAPolicyFromRunning(t *testing.T) {
	entry := ruled("pinned", policy{Rego: good}, "r.1")
	const line = "policy = [\"policy\", \".gragas/presets/conftest\"]\n"
	for name, c := range map[string]struct {
		config                 string
		lines, missing, unread int
	}{
		"the line added":           {line, 0, 0, 0},
		"no line":                  {"policy = \"policy\"\n", 0, 1, 0},
		"a namespace without it":   {line + "namespace = [\"main\"]\n", 1, 0, 0},
		"a namespace with it":      {line + "namespace = [\"gragas.pinned\"]\n", 0, 0, 0},
		"every namespace":          {line + "namespace = \"main\"\nall-namespaces = true\n", 0, 0, 0},
		"a config it cannot serve": {line + "ignore = \"x\"\n", 0, 0, 1},
	} {
		got, err := Conftest{}.Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Own:      []wire.File{file(configFile, c.config)},
		})
		if err != nil || len(got.Lines) != c.lines || len(got.Missing) != c.missing || len(got.Unread) != c.unread {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
