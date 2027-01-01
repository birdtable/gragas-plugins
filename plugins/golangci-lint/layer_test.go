package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheLayerRowIsRed: a depguard rule that keeps internal/core from the adapter, written in the two forms gragas
// fills a folder in: "**/internal/core/**" for its files, and the import path with "$" and with "/" for the ban. The
// pinned golangci-lint finds the package itself and the one below it from a file right in core and from one further
// down, and leaves alone a package and a folder whose names only start the same.
func TestTheLayerRowIsRed(t *testing.T) {
	tool := pinnedTool(t)
	const options = `{"rules":{"core":{"files":["**/internal/core/**"],"deny":[` +
		`{"pkg":"example.test/p/internal/adapter$","desc":"core holds no adapter"},` +
		`{"pkg":"example.test/p/internal/adapter/","desc":"core holds no adapter"}]}}}`
	entry := wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"r.1"},
		Options: wire.Value(options)}
	built, err := newTest(t).Build(wire.BuildRequest{ToolVersion: "2.15.0",
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: entry}}}},
		Inputs:   []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}})
	if err != nil {
		t.Fatal(err)
	}
	imports := func(pkg, path string) string {
		return "// Package " + pkg + " is a fixture.\npackage " + pkg + "\n\nimport _ \"example.test/p/internal/" + path + "\" // a fixture\n"
	}
	// The folder in its long form. Windows can name a temp folder in the short one, git answers with the long one,
	// and the tool then writes each path as a walk up from one to the other.
	dir, err := confine.Resolve(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for file, data := range map[string]string{
		built.Files[0].Path:         built.Files[0].Text,
		"go.mod":                    "module example.test/p\n\ngo 1.22\n",
		"internal/adapter/a.go":     "// Package adapter is a fixture.\npackage adapter\n",
		"internal/adapter/sub/s.go": "// Package sub is a fixture.\npackage sub\n",
		"internal/adapterx/x.go":    "// Package adapterx is a fixture.\npackage adapterx\n",
		"internal/core/direct.go":   imports("core", "adapter"),
		"internal/core/near.go":     imports("core", "adapterx"),
		"internal/core/in/below.go": imports("in", "adapter/sub"),
		"internal/corex/beside.go":  imports("corex", "adapter"),
	} {
		full := filepath.Join(dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The built file counts its paths from the repository's root.
	if out, err := exec.CommandContext(t.Context(), "git", "init", "-q", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out, code := runIn(t, tool, dir, built.Files[0].Path)
	// On Windows the tool writes a finding's path with backslashes.
	out = "\n" + strings.ReplaceAll(out, `\`, "/")
	for _, red := range []string{"internal/core/direct.go:", "internal/core/in/below.go:"} {
		if code != 1 || !strings.Contains(out, "\n"+red) {
			t.Errorf("want a finding in %s, exit %d:\n%s", red, code, out)
		}
	}
	for _, green := range []string{"internal/core/near.go:", "internal/corex/"} {
		if strings.Contains(out, green) {
			t.Errorf("want no finding in %s:\n%s", green, out)
		}
	}
}
