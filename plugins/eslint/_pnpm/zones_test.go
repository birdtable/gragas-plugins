package pnpmcheck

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

// TestESLintHoldsTheZonesFromAnyFolder: the zones are read from the root in a run from a package's folder too, and an
// import without an extension, and one through a package's own path alias, are resolved. Risk: the rule passes in
// silence where it matches no zone or cannot resolve an import.
func TestESLintHoldsTheZonesFromAnyFolder(t *testing.T) {
	out := t.TempDir()
	program := filepath.Join(out, "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if text, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	project := t.TempDir()
	write := func(name, text string) {
		full := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"package.json", "package-lock.json"} {
		data, err := os.ReadFile(filepath.Join("matrix", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, string(data))
	}
	install := exec.Command("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")
	install.Dir = project
	if text, err := install.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	const options = `{"zones":[{"target":["apps/*/src/model/**"],"from":["apps/*/src/core/**"],"message":"one way"}]}`
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "import-x/no-restricted-paths", Target: "source", Severity: wire.SeverityError, Rules: []string{"layers"}, Options: wire.Value(options)},
		Files: []string{"**/*.{js,ts}"}, Exempt: []string{}}
	var built wire.BuildResponse
	call(t, program, "build", wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}},
		VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}, &built)
	write(".gragas/presets/eslint/eslint.config.mjs", built.Files[0].Text)
	write("eslint.config.mjs", "import g from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...g];\n")
	write("apps/web/eslint.config.mjs", "import g from \"../../.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...g];\n")
	write("apps/web/tsconfig.json", `{"compilerOptions":{"paths":{"#core/*":["./src/core/*"]}},"include":["src"]}`)
	write("apps/web/src/core/db.ts", "export const db = 1;\n")
	write("apps/web/src/model/user.ts", "import { db } from \"../core/db\";\nimport { db as other } from \"#core/db\";\nexport const user = [db, other];\n")
	for folder, args := range map[string][]string{"": {"apps/web/src"}, "apps/web": {"src"}} {
		cmd := exec.Command(filepath.Join(project, "node_modules", ".bin", "eslint"), append([]string{"--format", "json"}, args...)...)
		cmd.Dir = filepath.Join(project, filepath.FromSlash(folder))
		text, err := cmd.Output()
		var printed []struct {
			Messages []struct {
				RuleID string `json:"ruleId"`
				Line   int    `json:"line"`
			} `json:"messages"`
		}
		if json.Unmarshal(text, &printed) != nil {
			t.Fatalf("from %q: %v\n%s", folder, err, text)
		}
		var lines []int
		for _, f := range printed {
			for _, m := range f.Messages {
				if m.RuleID == "import-x/no-restricted-paths" {
					lines = append(lines, m.Line)
				}
			}
		}
		slices.Sort(lines)
		if !slices.Equal(lines, []int{1, 2}) {
			t.Errorf("from %q: the zone is red at %v, want 1 and 2\n%s", folder, lines, strings.TrimSpace(string(text)))
		}
	}

	// read and compare run the same file: ESLint prints the basePath as this machine's path
	const target, own = ".gragas/presets/eslint/eslint.config.mjs", "eslint.config.mjs"
	const kept = "import g from \"./" + target + "\";\nexport default [...g];\n"
	text := built.Files[0].Text
	ofBuilt, ofKept := gathered(t, program, project, text, target, text), gathered(t, program, project, text, own, kept)
	var compared wire.CompareResponse
	call(t, program, "compare", wire.CompareRequest{ToolVersion: "10.16.0",
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}},
		Built:    []wire.File{{Path: target, Data: wire.Bytes{Data: []byte(text)}}}, BuiltResults: ofBuilt.Have,
		Own: []wire.File{{Path: own, Data: wire.Bytes{Data: []byte(kept)}}}, Results: ofKept.Have}, &compared)
	covered := slices.ContainsFunc(compared.Lines, func(l wire.CompareLine) bool { return l.Rule == "layers" && l.Verdict == "covered" })
	if !covered || len(compared.Unseen)+len(compared.Unread)+len(compared.Missing) > 0 {
		t.Errorf("compare: lines %+v, missing %+v, unread %+v, unseen %+v", compared.Lines, compared.Missing, compared.Unread, compared.Unseen)
	}
	var read wire.EntriesResponse
	call(t, program, "entries", wire.EntriesRequest{Gathered: ofKept, Target: "source"}, &read)
	for _, e := range read.Entries {
		if strings.Contains(string(e.Options), "basePath") || strings.Contains(string(e.Options), project) {
			t.Errorf("the read holds %s with a path of this machine: %s", e.Key, e.Options)
		}
	}
	if !slices.ContainsFunc(read.Entries, func(e wire.Entry) bool { return e.Key == "import-x/no-restricted-paths" }) {
		t.Errorf("the read does not hold the zones: %+v", read.Entries)
	}
}
