package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const listsOne = "Status: Loaded successfully.\n  Enabled rules:\n    suspicious/noDebugger\n"

// TestEntriesOfANarrowList holds that no rule reads as on where a list of includes may leave files out.
func TestEntriesOfANarrowList(t *testing.T) {
	entries := func(config string, more ...wire.Result) error {
		_, err := Biome{}.Entries(wire.EntriesRequest{Gathered: gathered(conf("biome.json", config), append(more, ran(0, listsOne, ""))...), Target: "source"})
		return err
	}
	for _, key := range []string{"linter", "files"} {
		for _, list := range []string{`[]`, `["src/**"]`, `["**","!dist"]`, `["a.ts"]`} {
			err := entries(`{"` + key + `":{"includes":` + list + `}}`)
			if err == nil || !strings.Contains(err.Error(), key+".includes") {
				t.Errorf("%s.includes %s: %v", key, list, err)
			}
		}
		if err := entries(`{"extends":["./a.json"],"`+key+`":{"includes":["**"]}}`, read("a.json", `{"`+key+`":{"includes":["src"]}}`)); err == nil {
			t.Errorf("a narrow %s.includes of an extended file is read", key)
		}
		if err := entries(`{"` + key + `":{"includes":["**"]}}`); err != nil {
			t.Errorf("%s.includes of everything: %v", key, err)
		}
		if err := entries(`{"overrides":[{"includes":["a.ts"],"` + key + `":{"includes":[]}}]}`); err == nil {
			t.Errorf("%s.includes in an override is read", key)
		}
	}
}

// TestNoWayBack holds the lists of which the plugin cannot say that they take the fixture.
func TestNoWayBack(t *testing.T) {
	const clean = `{"summary":{"unchanged":1},"diagnostics":[]}`
	for _, c := range [][2]string{
		{`["**","!src","src/a.ts"]`, "src/a.ts"}, {`["**","!src","**"]`, "src/a.ts"},
		{`["**","!/src"]`, "src/a.ts"}, {`["**","!."]`, "a.ts"},
	} {
		got, err := Biome{}.Findings(wire.FindingsRequest{Gathered: gathered(conf("biome.json", `{"linter":{"includes":`+c[0]+`}}`), ran(0, clean, "")), Fixtures: []string{c[1]}})
		if err != nil || got.Ran {
			t.Errorf("linter.includes %s: ran %v, %v", c[0], got.Ran, err)
		}
	}
}

// TestExitWithoutAFinding holds that a run that failed and lists nothing is no clean one.
func TestExitWithoutAFinding(t *testing.T) {
	got, err := Biome{}.Findings(wire.FindingsRequest{Gathered: gathered(conf("biome.json", "{}"), ran(1, `{"summary":{"unchanged":1},"diagnostics":[]}`, "boom")), Fixtures: []string{sheet}})
	if err != nil || got.Ran {
		t.Errorf("exit 1 with no diagnostic: ran %v, %v", got.Ran, err)
	}
}
