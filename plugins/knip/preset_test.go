package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// knipPreset is the config the preset op writes for entries, as knip would read it, and the op's error.
func knipPreset(t *testing.T, version string, entries ...wire.PresetEntry) (settings, error) {
	t.Helper()
	var s settings
	resp, err := Knip{}.Preset(wire.PresetRequest{ToolVersion: version, Entries: entries})
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal([]byte(resp.Files[0].Text), &s); err != nil {
		t.Fatal(err)
	}
	return s, nil
}

func on(key string) wire.PresetEntry {
	return wire.PresetEntry{Key: key, Severity: wire.SeverityError}
}

func off(key string) wire.PresetEntry { return wire.PresetEntry{Key: key, Off: true} }

// The preset reports the types its entries turn on and no other.
func TestPresetReportsOnlyWhatIsBound(t *testing.T) {
	s, err := knipPreset(t, "6.56.0", on("dependencies"), on("exports"), off("files"))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for k, v := range s.reported() {
		if v {
			got = append(got, k)
		}
	}
	slices.Sort(got)
	if want := []string{"dependencies", "exports"}; !slices.Equal(got, want) {
		t.Errorf("the preset reports %v, want %v: %+v", got, want, s)
	}
}

// An include list replaces knip's default set, so the list a preset writes for cycles still reports a bound subpaths.
func TestPresetKeepsSubpathsBesideCycles(t *testing.T) {
	for _, entries := range [][]wire.PresetEntry{{on("cycles"), on("subpaths")}, {on("subpaths"), on("cycles")}} {
		s, err := knipPreset(t, "6.56.0", entries...)
		if err != nil {
			t.Fatal(err)
		}
		if !s.reported()["subpaths"] {
			t.Errorf("entries %v: the preset does not report subpaths: include %v", entries, s.Include)
		}
	}
	s, err := knipPreset(t, "6.44.1", on("cycles"))
	if err != nil {
		t.Fatal(err)
	}
	if s.reported()["subpaths"] {
		t.Errorf("6.44.1 has no subpaths, and the include list names it: %v", s.Include)
	}
}

// A preset never turns a type on that knip would not report: it is refused.
func TestPresetRefusesWhatKnipCannotReport(t *testing.T) {
	for name, c := range map[string]struct {
		version string
		entries []wire.PresetEntry
	}{
		"devDependencies with dependencies not bound":     {"6.56.0", []wire.PresetEntry{on("devDependencies")}},
		"devDependencies under dependencies off":          {"6.56.0", []wire.PresetEntry{off("dependencies"), on("devDependencies")}},
		"optionalPeerDependencies under dependencies off": {"6.56.0", []wire.PresetEntry{on("optionalPeerDependencies"), off("dependencies")}},
		"subpaths before 6.45.0":                          {"6.44.1", []wire.PresetEntry{on("subpaths")}},
	} {
		if s, err := knipPreset(t, c.version, c.entries...); err == nil {
			t.Errorf("%s: the preset was written: %+v", name, s)
		}
	}
	if _, err := knipPreset(t, "6.56.0", off("dependencies"), off("devDependencies")); err != nil {
		t.Errorf("both off is refused: %v", err)
	}
}

// A project file sent at another path than the merge's file is refused.
func TestMergeRefusesAProjectFileAtAnotherPath(t *testing.T) {
	file := func(path string) []wire.File {
		return []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(`{}`)}}}
	}
	_, err := Knip{}.Merge(wire.MergeRequest{ToolVersion: "6.56.0", Preset: file("knip.json"), Project: file("project.json")})
	if err == nil || !strings.Contains(err.Error(), "not at project.json") {
		t.Fatalf("want a refusal naming the path, got %v", err)
	}
}

// Each weakening by the project's file is noted, an include list of its own among them.
func TestMergeNotesAnIncludeThatDropsATypeOfThePreset(t *testing.T) {
	file := func(text string) []wire.File {
		return []wire.File{{Path: "knip.json", Data: wire.Bytes{Data: []byte(text)}}}
	}
	resp, err := Knip{}.Merge(wire.MergeRequest{ToolVersion: "6.56.0", Preset: file(`{"rules":{"exports":"error","files":"error"}}`), Project: file(`{"include":["files"]}`)})
	if err != nil {
		t.Fatal(err)
	}
	// The preset reports its rules and knip's default set, and the include list drops all of it but files.
	if !slices.Contains(resp.Notes, "the project's file turns off exports, which the preset reports") ||
		!slices.Contains(resp.Notes, "the project's file turns off unlisted, which the preset reports") ||
		slices.ContainsFunc(resp.Notes, func(n string) bool { return strings.Contains(n, " files,") }) {
		t.Errorf("want a note for each type dropped and none for files: %q", resp.Notes)
	}
}
