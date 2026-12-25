package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The order of Stylelint's overrides, held to the real Stylelint in a made-up project: a rule left out of a folder is
// off there and on elsewhere, and the project's own line for that folder still wins. It installs a package, so it runs
// on a hosted runner only.
func TestBuiltConfigInARealProject(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("did not run: it installs Stylelint, which only a hosted runner does")
	}
	entry := func(key, rule, value string, files ...string) packageEntry {
		e := packageEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Rules: []string{rule}}, Files: files}
		if value != "" {
			e.Value = json.RawMessage(value)
		}
		return e
	}
	got, err := Stylelint{}.build(buildRequest{
		Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{
			entry("color-no-hex", "colors", ""),
			entry("unit-allowed-list", "units", `["rem"]`, "apps/web/theme/**"),
		}}},
		LeftOut: []decision{
			{Rule: "colors", Folders: []string{"apps/web/legacy", "apps/web/own"}},
			{Rule: "units", Folders: []string{"apps/web/theme/old"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range got.Files {
		put(presetsDir+"/"+f.Path, f.Text)
	}
	put("apps/web/.stylelintrc.json", `{"extends":["`+got.Lines[0].Target+`"],"overrides":[{"files":["own/**"],"rules":{"color-no-hex":true}}]}`)
	const css = "a { color: #fff; width: 1px; }\n"
	sheets := []string{"a.css", "legacy/b.css", "own/c.css", "theme/d.css", "theme/old/e.css"}
	for _, s := range sheets {
		put("apps/web/"+s, css)
	}
	install := exec.CommandContext(t.Context(), "npm", "install", "--ignore-scripts", "--no-save", "--save-exact", "stylelint@18.2.0")
	install.Dir = dir
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("npm: %v: %s", err, out)
	}
	run := exec.CommandContext(t.Context(), "node", filepath.Join(dir, "node_modules/stylelint/bin/stylelint.mjs"),
		"**/*.css", "--formatter", "json", "--output-file", filepath.Join(dir, "report.json"))
	run.Dir = filepath.Join(dir, "apps/web")
	out, runErr := run.CombinedOutput()
	report, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		t.Fatalf("no report (%v): %s", runErr, out)
	}
	var results []result
	if err := json.Unmarshal(report, &results); err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, r := range results {
		rel, err := filepath.Rel(run.Dir, r.Source)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range r.Warnings {
			found = append(found, filepath.ToSlash(rel)+" "+w.Rule)
		}
	}
	slices.Sort(found)
	want := []string{
		"a.css color-no-hex",
		"own/c.css color-no-hex",
		"theme/d.css color-no-hex",
		"theme/d.css unit-allowed-list",
		"theme/old/e.css color-no-hex",
		"theme/old/e.css unit-allowed-list",
	}
	if !slices.Equal(found, want) {
		t.Errorf("found:\n%s\nbuilt:\n%s", strings.Join(found, "\n"), got.Files[0].Text)
	}
}
