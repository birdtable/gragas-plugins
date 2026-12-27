package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestThePathsHoldFromAModuleBelowTheRoot runs the pinned golangci-lint with one built file at the root, from the
// folder of the root's module and from that of a module below it, with a rule left out in the second only. Risk: the
// built file's paths are counted from the folder the tool starts in, so what was left out below the root is reported.
// Planted failure: the same file with wd as its path mode reports it.
func TestThePathsHoldFromAModuleBelowTheRoot(t *testing.T) {
	tool, err := exec.LookPath(realTool)
	if err != nil {
		if os.Getenv("CI") == "true" {
			t.Fatalf("CI has no %s, so no built file was run: %v", realTool, err)
		}
		t.Skipf("did not run: no %s, so no built file was run", realTool)
	}
	if tool, err = filepath.Abs(tool); err != nil {
		t.Fatal(err)
	}
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: "error", Rules: []string{rule}}}
	}
	// A project's own exclusion, written from the root as a project writes it.
	own := []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte("linters:\n  exclusions:\n    rules:\n      - path: ^internal/a/\n        linters: [errcheck, unused]\n      - path: ^sub/internal/b/\n        linters: [errcheck, unused]\n")}}}
	built, err := p.Build(wire.BuildRequest{
		Own:         own,
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry("errcheck", "errors"), entry("unused", "dead")}}},
		LeftOut:     []wire.RuleLeftOut{{Rule: "errors", Folders: []string{"sub"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The long name of the folder: on Windows t.TempDir gives a short (8.3) one, git answers with the long one, and the
	// built file counts its paths from git's answer.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		at := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Both modules hold the same two faults, so what differs between their runs is the file's doing.
	const faults = "\n\nimport \"os\"\n\nfunc F() { os.Remove(\"x\") }\n\nfunc dead() {}\n"
	write("go.mod", "module example.test/root\n\ngo 1.24\n")
	write("a.go", "package root"+faults)
	write("sub/go.mod", "module example.test/sub\n\ngo 1.24\n")
	write("internal/a/c.go", "package a"+faults)
	write("sub/b.go", "package sub"+faults)
	write("sub/internal/b/d.go", "package b"+faults)
	// Where the engine places the file.
	const at = ".gragas/presets/golangci-lint/.golangci.yml"
	lint := func(folder string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), tool, "run", "--allow-parallel-runners", "-c", filepath.Join(root, at), "./...")
		cmd.Dir = filepath.Join(root, folder)
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOLANGCI_LINT_CACHE="+t.TempDir())
		// Exit 1 is the tool's answer for a finding; what it says is what is held to.
		out, _ := cmd.CombinedOutput()
		return string(out)
	}

	// A run's folder is no repository: the built file cannot count from one, and a fixture run's copy can.
	write(at, built.Files[0].Text)
	if out := lint("."); strings.Contains(out, "(unused)") {
		t.Errorf("gitroot outside a repository gave findings, so a fixture run needs no copy:\n%s", out)
	}
	if out, err := exec.CommandContext(t.Context(), "git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	write(at, built.Files[0].Text)
	if out := lint("."); !strings.Contains(out, "(errcheck)") || !strings.Contains(out, "(unused)") {
		t.Errorf("the root's module lacks a finding:\n%s\n%s", out, built.Files[0].Text)
	}
	if out := lint("."); strings.Contains(filepath.ToSlash(out), "internal/a/") {
		t.Errorf("the project's exclusion hit nothing:\n%s\n%s", out, built.Files[0].Text)
	}
	if out := lint("sub"); strings.Contains(out, "(errcheck)") || !strings.Contains(out, "(unused)") {
		t.Errorf("the module below the root: want unused and no errcheck:\n%s\n%s", out, built.Files[0].Text)
	}
	if out := lint("sub"); strings.Contains(filepath.ToSlash(out), "internal/b/") {
		t.Errorf("the project's exclusion hit nothing from the module below the root:\n%s", out)
	}

	wd := strings.Replace(built.Files[0].Text, `"relative-path-mode": "gitroot"`, `"relative-path-mode": "wd"`, 1)
	if wd == built.Files[0].Text {
		t.Fatalf("the built file holds no path mode to change:\n%s", wd)
	}
	write(at, wd)
	// From the root the two modes hit the same files.
	if out := lint("."); strings.Contains(filepath.ToSlash(out), "internal/a/") || !strings.Contains(out, "(unused)") {
		t.Errorf("with wd at the root the project's exclusion hits other files:\n%s", out)
	}
	if out := lint("sub"); !strings.Contains(out, "(errcheck)") || !strings.Contains(filepath.ToSlash(out), "internal/b/") {
		t.Errorf("with wd the module below the root still drops errcheck, so this run proves nothing about gitroot:\n%s", out)
	}
}
