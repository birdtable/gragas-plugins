package main

// On the trial branch alone: builds each case's files with Build, and writes the proof's argv and placed files as
// Plan gives them.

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
		words := strings.Fields(read1(t, filepath.Join(dir, ".policies")))
		text := read1(t, filepath.Join(os.Getenv("TRIAL_POLICIES"), words[0]+".rego"))
		e := ruled(words[0], map[string]string{"rego": text, "read": "lines"}, "r."+words[0])
		e.Files = words[1:]
		out, err := buildOf(wire.BuildRequest{}, e)
		if err != nil {
			t.Fatal(dir, err)
		}
		var rulebookFiles []wire.File
		for _, f := range out.Files {
			put(t, filepath.Join(dir, filepath.FromSlash(presetsDir), f.Path), f.Text)
			if strings.HasSuffix(f.Path, ".rego") {
				rulebookFiles = append(rulebookFiles, file(presetsDir+"/"+f.Path, f.Text))
			}
		}
		names, err := os.ReadFile(filepath.Join(dir, ".fixtures"))
		if err != nil {
			continue
		}
		fixtures := strings.Fields(string(names))
		have := []wire.Result{read(0, 0, rulebookFiles...)}
		var got wire.PlanResponse
		for round := 1; round < 3 && !got.Final; round++ {
			got, err = Conftest{}.Plan(wire.PlanRequest{Gathered: gathered([]wire.Config{conf(configFile, "")}, have...),
				For: wire.ForRun, Target: "config", Round: round, Fixtures: fixtures})
			if err != nil {
				t.Fatal(dir, err)
			}
			for i, s := range got.Steps {
				if s.Read != nil {
					have = append(have, read(round, i, file(s.Read.Glob, read1(t, filepath.Join(dir, filepath.FromSlash(s.Read.Glob))))))
				}
			}
		}
		if !got.Final || len(got.Steps) != 1 {
			t.Fatalf("%s: %+v", dir, got)
		}
		for _, f := range got.Steps[0].Run.Place {
			put(t, filepath.Join(dir, filepath.FromSlash(f.Path)), f.Data.Text())
		}
		put(t, filepath.Join(dir, ".proof"), strings.ReplaceAll(strings.Join(got.Steps[0].Run.Argv, "\n"), "{scratch}", filepath.ToSlash(dir))+"\n")
	}
}

func read1(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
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
