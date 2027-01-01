package main

// On the trial branch alone: builds each case's files with Build, and writes the proof's argv as Plan gives it.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestTrialBuild(t *testing.T) {
	cases, err := filepath.Glob(filepath.Join(os.Getenv("TRIAL_OUT"), "*"))
	if err != nil || len(cases) == 0 {
		t.Fatal("no case", err)
	}
	for _, dir := range cases {
		spec, err := os.ReadFile(filepath.Join(dir, ".policies"))
		if err != nil {
			t.Fatal(err)
		}
		var entries []wire.BuildEntry
		for _, line := range strings.Split(strings.TrimSpace(string(spec)), "\n") {
			words := strings.Fields(line)
			text, err := os.ReadFile(filepath.Join(os.Getenv("TRIAL_POLICIES"), words[0]+".rego"))
			if err != nil {
				t.Fatal(err)
			}
			e := ruled(words[0], policy{Rego: string(text)}, "r."+words[0])
			e.Files = words[1:]
			entries = append(entries, e)
		}
		out, err := buildOf(wire.BuildRequest{}, entries...)
		if err != nil {
			t.Fatal(dir, err)
		}
		var rulebookFiles []wire.File
		for _, f := range out.Files {
			path := filepath.Join(dir, filepath.FromSlash(presetsDir), f.Path)
			put(t, path, f.Text)
			if strings.HasSuffix(f.Path, ".rego") {
				rulebookFiles = append(rulebookFiles, file(presetsDir+"/"+f.Path, f.Text))
			}
		}
		fixtures, err := os.ReadFile(filepath.Join(dir, ".fixtures"))
		if err != nil {
			continue
		}
		config := []wire.Config{conf(configFile, "")}
		got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, read(0, 0, rulebookFiles...)),
			For: wire.ForRun, Target: "config", Round: 1, Fixtures: strings.Fields(string(fixtures))})
		if err != nil || len(got.Steps) != 1 {
			t.Fatalf("%s: %+v, %v", dir, got, err)
		}
		for _, f := range got.Steps[0].Run.Place {
			put(t, filepath.Join(dir, filepath.FromSlash(f.Path)), string(f.Data.Data))
		}
		put(t, filepath.Join(dir, ".proof"), strings.ReplaceAll(strings.Join(got.Steps[0].Run.Argv, "\n"), "{scratch}", dir)+"\n")
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}
