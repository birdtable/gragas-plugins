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

// TestESLintReadsTheStylesheetFromAnyFolder: the stylesheet is found in a run from a package's folder, a class of a
// plugin that does not load is reported and not passed over, and a stylesheet that is not there stops the run. Risk:
// the rules judge by Tailwind's default theme, or by none, and say nothing.
func TestESLintReadsTheStylesheetFromAnyFolder(t *testing.T) {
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
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "better-tailwindcss/no-unknown-classes", Target: "source", Severity: wire.SeverityError,
		Rules: []string{"classes"}, Options: wire.Value(`{"entryPoint":"styles/app.css"}`)}, Files: []string{"**/*.ts", "**/*.tsx"}, Exempt: []string{}}
	var built wire.BuildResponse
	call(t, program, "build", wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}},
		VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}, &built)
	const target, own = ".gragas/presets/eslint/eslint.config.mjs", "eslint.config.mjs"
	text := built.Files[0].Text
	kept := "import g from \"./" + target + "\";\nexport default [...g];\n"
	write(target, text)
	write(own, kept)
	write("apps/web/eslint.config.mjs", "import g from \"../../"+target+"\";\nexport default [...g];\n")
	write("styles/app.css", "@import \"tailwindcss\";\n@plugin \"./missing.js\";\n@utility mine { color: red; }\n")
	write("apps/web/src/a.tsx", "export const a = <div className=\"mine flex\" />;\nexport const b = <div className=\"from-the-plugin\" />;\n")
	run := func(folder string, args ...string) ([]int, string, error) {
		cmd := exec.Command(filepath.Join(project, "node_modules", ".bin", "eslint"), append([]string{"--format", "json"}, args...)...)
		cmd.Dir = filepath.Join(project, filepath.FromSlash(folder))
		var stderr strings.Builder
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		var printed []struct {
			Messages []struct {
				RuleID string `json:"ruleId"`
				Line   int    `json:"line"`
			} `json:"messages"`
		}
		var lines []int
		if json.Unmarshal(stdout, &printed) == nil {
			for _, f := range printed {
				for _, m := range f.Messages {
					lines = append(lines, m.Line)
				}
			}
		}
		slices.Sort(lines)
		return lines, stderr.String() + string(stdout), err
	}
	for folder, arg := range map[string]string{"": "apps/web/src", "apps/web": "src"} {
		if lines, said, err := run(folder, arg); !slices.Equal(lines, []int{2}) {
			t.Errorf("from %q: red at %v, want the plugin's class at 2 alone: %v\n%s", folder, lines, err, said)
		}
	}
	ofBuilt, ofKept := gathered(t, program, project, text, target, text), gathered(t, program, project, text, own, kept)
	var compared wire.CompareResponse
	call(t, program, "compare", wire.CompareRequest{ToolVersion: "10.16.0",
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry}}},
		Built:    []wire.File{{Path: target, Data: wire.Bytes{Data: []byte(text)}}}, BuiltResults: ofBuilt.Have,
		Own: []wire.File{{Path: own, Data: wire.Bytes{Data: []byte(kept)}}}, Results: ofKept.Have}, &compared)
	covered := slices.ContainsFunc(compared.Lines, func(l wire.CompareLine) bool { return l.Rule == "classes" && l.Verdict == "covered" })
	if !covered || len(compared.Unseen)+len(compared.Unread)+len(compared.Missing) > 0 {
		t.Errorf("compare: lines %+v, missing %+v, unread %+v, unseen %+v", compared.Lines, compared.Missing, compared.Unread, compared.Unseen)
	}
	var read wire.EntriesResponse
	call(t, program, "entries", wire.EntriesRequest{Gathered: ofKept, Target: "source"}, &read)
	for _, e := range read.Entries {
		if e.Key == entry.Key && string(e.Options) != `{"entryPoint":"styles/app.css","ignore":[]}` || strings.Contains(string(e.Options), project) {
			t.Errorf("the read holds %s with %s", e.Key, e.Options)
		}
	}
	if !slices.ContainsFunc(read.Entries, func(e wire.Entry) bool { return e.Key == entry.Key }) {
		t.Errorf("the read does not hold the rule: %+v", read.Entries)
	}
	if err := os.Remove(filepath.Join(project, "styles", "app.css")); err != nil {
		t.Fatal(err)
	}
	if lines, said, err := run("", "apps/web/src"); err == nil || !strings.Contains(said, "the stylesheet") {
		t.Errorf("with no stylesheet: %v, red at %v\n%s", err, lines, said)
	}
}
