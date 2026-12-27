package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheBuiltFilesConfigIsReadOutsideARepository: the engine reads a config in a scratch folder, which is no git
// repository, and the built file counts its paths from one. Risk: the tool ends with nothing printed, and golangci-lint's
// rules are checked in no project.
func TestTheBuiltFilesConfigIsReadOutsideARepository(t *testing.T) {
	tool, err := exec.LookPath(realTool)
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s, so no config was read: %v", realTool, err)
		}
		t.Skipf("did not run: no %s, so no config was read", realTool)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	built, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{
			{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: "error", Rules: []string{"errors"}}},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	const at = ".golangci.yml"
	// The built file as it is, and a project's own file in each mode that needs something round it.
	for name, text := range map[string]string{
		"the built file": built.Files[0].Text,
		"gomod":          "version: \"2\"\nrun:\n  relative-path-mode: gomod\nlinters:\n  default: none\n  enable: [errcheck]\n",
		"cfg":            "version: \"2\"\nrun:\n  relative-path-mode: cfg\nlinters:\n  default: none\n  enable: [errcheck]\n",
	} {
		t.Run(name, func(t *testing.T) {
			g := wire.Gathered{Config: []wire.Config{{Path: at, Data: &wire.Bytes{Data: []byte(text)}}}}
			plan, err := p.Plan(wire.PlanRequest{Gathered: g, For: wire.ForConfig, Target: "source"})
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			run := plan.Steps[0].Run
			// The engine places the config itself, and then what the run asks for.
			for _, f := range append([]wire.File{{Path: at, Data: wire.Bytes{Data: []byte(text)}}}, run.Place...) {
				if err := os.WriteFile(filepath.Join(dir, f.Path), f.Data.Raw(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var argv []string
			for _, a := range run.Argv {
				argv = append(argv, strings.Replace(a, "{scratch}", dir, 1))
			}
			cmd := exec.CommandContext(t.Context(), tool, argv...)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "GOWORK=off", "GOLANGCI_LINT_CACHE="+t.TempDir())
			var stdout, stderr strings.Builder
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			exit := 0
			var ended *exec.ExitError
			if err := cmd.Run(); errors.As(err, &ended) {
				exit = ended.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			out, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: g.Config, Have: []wire.Result{{
				Kind: wire.KindRun, Exit: &exit,
				Stdout: &wire.Bytes{Data: []byte(stdout.String())}, Stderr: &wire.Bytes{Data: []byte(stderr.String())},
			}}}, Target: "source"})
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr.String())
			}
			for _, e := range out.Entries {
				if e.Key == "errcheck" && e.On {
					return
				}
			}
			t.Errorf("errcheck is not read as on: %v", out.Entries)
		})
	}
}
