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
		// What YAML takes and JSON does not, in a file that is copied: a key with no value, ~, True and 0x10.
		"an empty key": "version: \"2\"\nrun:\n  relative-path-mode: gitroot\nlinters:\n  default: none\n  enable: [errcheck]\n  settings:\n    govet:\n",
		"a tilde":      "version: \"2\"\nrun:\n  relative-path-mode: gitroot\n  timeout: ~\nlinters:\n  default: none\n  enable: [errcheck]\n",
		"True":         "version: \"2\"\nrun:\n  relative-path-mode: gitroot\n  tests: True\n  concurrency: 0x10\nlinters:\n  default: none\n  enable: [errcheck]\n",
		// The tool reads a key in any case, so the copy sets the mode where the file has it.
		"keys in capitals": "version: \"2\"\nRun: {Relative-Path-Mode: gitroot}\nlinters:\n  default: none\n  enable: [errcheck]\n",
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

// TestAFailedConfigReadSaysTheToolsError: a print that is not read says how the run ended and the tool's own error, with
// no warning, no folder of the engine's in either of its forms, and no more than a message holds.
func TestAFailedConfigReadSaysTheToolsError(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const dir = "/var/folders/xy/scratch1"
	exit := 3
	stderr := "level=warning msg=\"[runner] skipped\"\nError: can't load config: open /private" + dir + "/a.yml and " + dir + "/b.yml\n" +
		"Error: " + strings.Repeat("abcdefgh ", 200)
	_, err = p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Scratch: dir, Have: []wire.Result{{
		Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{}, Stderr: &wire.Bytes{Data: []byte(stderr)},
	}}}, Target: "source"})
	if err == nil {
		t.Fatal("a print with nothing in it was read")
	}
	got := err.Error()
	for _, want := range []string{"exited 3", "can't load config"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
	for _, not := range []string{"warning", "/private", "/var/folders"} {
		if strings.Contains(got, not) {
			t.Errorf("%q in %q", not, got)
		}
	}
	// Cut between words: half a word could be half a login, which the engine would no longer know to hide.
	if !strings.HasSuffix(strings.TrimSuffix(got, " (at /have)"), " abcdefgh") {
		t.Errorf("cut inside a word: %q", got)
	}
	if len(got) > 600 {
		t.Errorf("%d bytes: %q", len(got), got)
	}
}

// TestACutTextDropsTheWordItWouldBreak: the engine hides a login by its shape, after the plugin has cut the text, so a
// cut leaves no part of a word. Wherever the cut falls in a login, none of it stays; a text with no white space goes.
func TestACutTextDropsTheWordItWouldBreak(t *testing.T) {
	const login = "https://name:hunter2@host.example/x"
	for before := mostWhy - len(login); before <= mostWhy; before++ {
		got := errorText(strings.Repeat("a", before-1) + " " + login + " tail")
		if strings.Contains(got, "name") && !strings.Contains(got, login) {
			t.Fatalf("%d before the login leaves a part of it: %q", before, got[len(got)-40:])
		}
	}
	if got := errorText(strings.Repeat("a", mostWhy+1)); got != "" {
		t.Errorf("a word longer than the cut stays: %d bytes", len(got))
	}
}
