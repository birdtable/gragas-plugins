package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestWhatOneEntryOfALinterSetsForAnotherIsSaid: golangci-lint holds a linter once, so what one rule asks reaches the
// others of it.
func TestWhatOneEntryOfALinterSetsForAnotherIsSaid(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(options string, severity wire.Severity, trial bool, files []string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: severity, Trial: trial, Rules: rules, Options: json.RawMessage(options)}, Files: files}
	}
	pkg := func(folder string, entries ...wire.BuildEntry) wire.BuildPackage {
		return wire.BuildPackage{Folder: folder, Entries: entries}
	}
	change := func(rule string) []wire.RuleChange {
		return []wire.RuleChange{{Rule: rule, Key: "errcheck", Target: "source", Value: json.RawMessage(`{"check-blank":true}`)}}
	}
	for name, c := range map[string]struct {
		packages []wire.BuildPackage
		changed  []wire.RuleChange
		want     []string
	}{
		"a setting of one package": {
			packages: []wire.BuildPackage{pkg("a", entry(`{"check-blank":true}`, "error", false, nil, "x")), pkg("b", entry(`{}`, "error", false, nil, "y"))},
			want:     []string{"y change-folder b"},
		},
		"a change for one of two rules": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, nil, "x", "y"))},
			changed:  change("x"),
			want:     []string{"y change "},
		},
		"two entries of a folder with their own files": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, []string{"a/**"}, "x"), entry(`{}`, "error", false, []string{"b/**"}, "y"))},
			want:     []string{"x files ", "y files "},
		},
		"an entry of the whole folder beside one with files": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, nil, "x"), entry(`{}`, "error", false, []string{"b/**"}, "y"))},
			want:     []string{"y files "},
		},
		"a trial beside an error": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, nil, "x"), entry(`{}`, "error", true, nil, "y"))},
			want:     []string{"y level-warn "},
		},
		"a change that reaches another entry of the folder": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, []string{"a/**"}, "x"), entry(`{}`, "error", false, nil, "y"))},
			changed:  change("x"),
			want:     []string{"x files ", "y change-folder "},
		},
		"a change no entry holds": {
			packages: []wire.BuildPackage{pkg("", entry(`{}`, "error", false, nil, "x"))},
			changed:  change("z"),
			want:     []string{"z change-folder "},
		},
	} {
		got, err := p.Build(wire.BuildRequest{
			ToolVersion: "2.15.0",
			Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
			Packages:    c.packages,
			Changed:     c.changed,
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var said []string
		for _, n := range got.NotDone {
			said = append(said, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
		}
		slices.Sort(said)
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: not done = %v, want %v", name, said, c.want)
		}
	}
}
