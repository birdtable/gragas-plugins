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
	own := []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte("linters:\n  exclusions:\n    rules:\n      - path: ^internal/a/\n        linters: [errcheck, unused]\n")}}}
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
	root := t.TempDir()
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
	lint := func(folder string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), tool, "run", "--allow-parallel-runners", "-c", filepath.Join(root, ".golangci.yml"), "./...")
		cmd.Dir = filepath.Join(root, folder)
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOLANGCI_LINT_CACHE="+t.TempDir())
		// Exit 1 is the tool's answer for a finding; what it says is what is held to.
		out, _ := cmd.CombinedOutput()
		return string(out)
	}

	write(".golangci.yml", built.Files[0].Text)
	if out := lint("."); !strings.Contains(out, "(errcheck)") || !strings.Contains(out, "(unused)") {
		t.Errorf("the root's module lacks a finding:\n%s\n%s", out, built.Files[0].Text)
	}
	if out := lint("."); strings.Contains(filepath.ToSlash(out), "internal/a/") {
		t.Errorf("the project's exclusion hit nothing:\n%s\n%s", out, built.Files[0].Text)
	}
	if out := lint("sub"); strings.Contains(out, "(errcheck)") || !strings.Contains(out, "(unused)") {
		t.Errorf("the module below the root: want unused and no errcheck:\n%s\n%s", out, built.Files[0].Text)
	}

	// The same file where gragas places a preset, its paths counted from there.
	const placedAt = ".gragas/presets/golangci-lint"
	at := placedAt
	below, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry("errcheck", "errors"), entry("unused", "dead")}}},
		LeftOut:     []wire.RuleLeftOut{{Rule: "errors", Folders: []string{"sub"}}},
		StandsAt:    at,
	})
	if err != nil {
		t.Fatal(err)
	}
	write(placedAt+"/.golangci.yml", below.Files[0].Text)
	placedLint := func(folder string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), tool, "run", "--allow-parallel-runners", "-c", filepath.Join(root, placedAt, ".golangci.yml"), "./...")
		cmd.Dir = filepath.Join(root, folder)
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOLANGCI_LINT_CACHE="+t.TempDir())
		out, _ := cmd.CombinedOutput()
		// The tool writes a path with the system's own separator.
		return filepath.ToSlash(string(out))
	}
	// Findings counts a finding's path from the file's folder, so the tool has to write it from there.
	if out := placedLint("."); !strings.Contains(out, "(errcheck)") || !strings.Contains(out, "../../../a.go") {
		t.Errorf("placed below .gragas: want errcheck at ../../../a.go:\n%s\n%s", out, below.Files[0].Text)
	}
	if out := placedLint("sub"); strings.Contains(out, "(errcheck)") || !strings.Contains(out, "(unused)") {
		t.Errorf("placed below .gragas, the module below the root: want unused and no errcheck:\n%s\n%s", out, below.Files[0].Text)
	}

	wd := strings.Replace(built.Files[0].Text, `"relative-path-mode": "cfg"`, `"relative-path-mode": "wd"`, 1)
	if wd == built.Files[0].Text {
		t.Fatalf("the built file holds no path mode to change:\n%s", wd)
	}
	write(".golangci.yml", wd)
	// From the root the two modes hit the same files.
	if out := lint("."); strings.Contains(filepath.ToSlash(out), "internal/a/") || !strings.Contains(out, "(unused)") {
		t.Errorf("with wd at the root the project's exclusion hits other files:\n%s", out)
	}
	if out := lint("sub"); !strings.Contains(out, "(errcheck)") {
		t.Errorf("with wd the module below the root still drops errcheck, so this run proves nothing about cfg:\n%s", out)
	}
}
