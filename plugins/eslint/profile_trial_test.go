package main

// Trial code, on a branch that is never merged: the entries step over what the real ESLint prints for a new project.
// PROFILE_PROJECT is a set-up project with ESLint installed, PROFILE_REQUEST where the entries request is written.

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestTrialProfile(t *testing.T) {
	project := os.Getenv("PROFILE_PROJECT")
	if project == "" {
		t.Skip("PROFILE_PROJECT is not set")
	}
	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var installed struct{ Version string }
	if err := json.Unmarshal(read("node_modules/eslint/package.json"), &installed); err != nil {
		t.Fatal(err)
	}
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	e := Eslint{p}
	gathered := wire.Gathered{ToolVersion: installed.Version, Config: []wire.Config{{Path: "eslint.config.js", Data: &wire.Bytes{Data: read("eslint.config.js")}}}, Have: []wire.Result{}}
	for round := 0; ; round++ {
		plan, err := e.Plan(wire.PlanRequest{Gathered: gathered, For: wire.ForConfig, Target: "source", Round: round})
		if err != nil {
			t.Fatal(err)
		}
		for i, step := range plan.Steps {
			result := wire.Result{Round: round, Step: i, Files: []wire.File{}}
			if step.Read != nil {
				result.Kind, result.Files = wire.KindRead, []wire.File{{Path: step.Read.Glob, Data: wire.Bytes{Data: read(step.Read.Glob)}}}
			} else {
				for _, f := range step.Run.Place {
					full := filepath.Join(project, filepath.FromSlash(f.Path))
					if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(full, f.Data.Data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				var argv []string
				for _, a := range step.Run.Argv {
					argv = append(argv, strings.ReplaceAll(a, "{scratch}", project))
				}
				cmd := exec.Command(filepath.Join(project, "node_modules", ".bin", step.Run.Program), argv...)
				cmd.Dir = project
				began := time.Now()
				out, err := cmd.Output()
				code := 0
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					code = exit.ExitCode()
				} else if err != nil {
					t.Fatal(err)
				}
				t.Logf("print %d: %v, exit %d, %d bytes, %d ms", i, argv, code, len(out), time.Since(began).Milliseconds())
				result.Kind, result.Exit, result.Stdout = wire.KindRun, &code, &wire.Bytes{Data: out}
			}
			gathered.Have = append(gathered.Have, result)
		}
		if plan.Final {
			break
		}
		if round > 8 {
			t.Fatal("the plan is never final")
		}
	}
	req := wire.EntriesRequest{Gathered: gathered, Target: "source"}
	body, err := json.Marshal(map[string]any{"contract": 4, "features": []string{}, "op": "entries", "body": req})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("PROFILE_REQUEST"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("request: %d bytes", len(body))
	cold := func() (wire.EntriesResponse, time.Duration) {
		prints, spans, parsed = sync.Map{}, map[string]*span{}, map[string]int{}
		began := time.Now()
		resp, err := e.Entries(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp, time.Since(began)
	}
	for range 20 {
		resp, took := cold()
		t.Logf("native entries: %d ms, %d entries", took.Milliseconds(), len(resp.Entries))
	}
	var out strings.Builder
	writeTrace(&out)
	t.Log("one native call:\n" + out.String())
}
