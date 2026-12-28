package main

// Trial code, on a branch that is never merged: writes the entries request over what the real ESLint prints for a new
// project. TRIAL_PROJECT is a set-up project with ESLint installed, TRIAL_REQUEST where the request is written.

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestTrialRequest(t *testing.T) {
	project := os.Getenv("TRIAL_PROJECT")
	if project == "" {
		t.Skip("TRIAL_PROJECT is not set")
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
				out, err := cmd.Output()
				code := 0
				var exit *exec.ExitError
				if errors.As(err, &exit) {
					code = exit.ExitCode()
				} else if err != nil {
					t.Fatal(err)
				}
				t.Logf("print %d: exit %d, %d bytes", i, code, len(out))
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
	features := []string{"cache-vars", "entry-except", "files-read", "off-entries", "pair-trees", "read-names", "refusal-list", "tool-baseline", "waive-rule"}
	body, err := json.Marshal(map[string]any{"contract": 4, "features": features, "op": "entries", "body": wire.EntriesRequest{Gathered: gathered, Target: "source"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("TRIAL_REQUEST"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("request: %d bytes, %d results", len(body), len(gathered.Have))
}
