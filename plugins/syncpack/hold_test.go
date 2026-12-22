package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// snapTo compares nothing where no snap target holds a dependency, and syncpack only warns of that.
func TestSnapToRefused(t *testing.T) {
	for _, targets := range []string{`[]`, `["no-such-package"]`, `["a"]`} {
		config := []wire.Config{conf(".syncpackrc.json", `{"versionGroups":[{"snapTo":`+targets+`}]}`)}
		_, err := Syncpack{}.Plan(wire.PlanRequest{Gathered: gathered(config), For: wire.ForConfig, Target: "source"})
		if err == nil || !strings.Contains(err.Error(), "snapTo") {
			t.Errorf("snapTo %s: %v, want a refusal that names it", targets, err)
		}
	}
}

// A run that read nothing exits 0 with nothing printed: the config read needs the probe's line, and a proof run a line
// for each fixture.
func TestFileNotRead(t *testing.T) {
	_, err := Syncpack{}.Entries(wire.EntriesRequest{Gathered: gathered(nil, ran(0, "", "", false)), Target: "source"})
	if err == nil || !strings.Contains(err.Error(), manifestName) {
		t.Errorf("entries with no line: %v, want an error that names %s", err, manifestName)
	}
	fixtures := []string{"packages/a/package.json", "packages/b/package.json"}
	for name, c := range map[string]struct{ stdout, unread string }{
		"nothing":    {"", "packages/a/package.json"},
		"one of two": {line("lodash", "packages/b/package.json", "IsHighestOrLowestSemver", "Valid", "none", "4.17.21", "4.17.21"), "packages/a/package.json"},
	} {
		got, err := Syncpack{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(0, c.stdout, "", false)), Fixtures: fixtures})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ran || !strings.Contains(got.Why, c.unread) {
			t.Errorf("%s: ran %t, %q, want a run that did not happen and names %s", name, got.Ran, got.Why, c.unread)
		}
	}
}

// The npm launcher exits 1 when a signal kills the binary. A run that finished with issues says so on stderr.
func TestKilledRun(t *testing.T) {
	stdout := line("lodash", "packages/a/package.json", "DiffersToHighestOrLowestSemver", "Fixable", "fix", "4.17.20", "4.17.21")
	got, err := Syncpack{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(1, stdout, "", false)), Fixtures: []string{"packages/a/package.json"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran {
		t.Errorf("a run that exits 1 and never says it found issues is read as whole: %v", got.Findings)
	}
}

// Only `syncpack update` asks a registry, so no run of this plugin reports the code.
func TestNoRegistryEntry(t *testing.T) {
	if slices.Contains(codes, "DiffersToNpmRegistry") {
		t.Error("DiffersToNpmRegistry is an entry, and `syncpack json` never reports it")
	}
}

// A project file sent at another path than the merge's file is refused.
func TestMergeRefusesAProjectFileAtAnotherPath(t *testing.T) {
	file := func(path string) []wire.File {
		return []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(`{}`)}}}
	}
	_, err := Syncpack{}.Merge(wire.MergeRequest{ToolVersion: "15.5.0", Preset: file("syncpackrc.json"), Project: file("project.json")})
	if err == nil || !strings.Contains(err.Error(), "not at project.json") {
		t.Fatalf("want a refusal naming the path, got %v", err)
	}
}

// A request that names no folder, as a preset read back does, is read by the probe's line and by nothing else.
func TestEntriesWithNoFolderNeedTheProbesLine(t *testing.T) {
	for stdout, ok := range map[string]bool{probed: true, clean: false} {
		g := gathered(nil, ran(0, stdout, "", false))
		g.Scratch = ""
		_, err := Syncpack{}.Entries(wire.EntriesRequest{Gathered: g, Target: "source"})
		if (err == nil) != ok {
			t.Errorf("want read %v of %q, got %v", ok, stdout, err)
		}
	}
}
