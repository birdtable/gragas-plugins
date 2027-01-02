package pnpmcheck

import (
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestESLintReadsTheStylesheetFromAnyFolder: the stylesheet is found in a run from a package's folder, a class of a
// plugin that does not load is reported and not passed over, and a stylesheet that is not there is reported and not passed over. Risk:
// the rules judge by Tailwind's default theme, or by none, and say nothing.
func TestESLintReadsTheStylesheetFromAnyFolder(t *testing.T) {
	program, project, write := tailwindProject(t)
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
		stdout, stderr, err := eslintRun(filepath.Join(project, filepath.FromSlash(folder)), project, args...)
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
		return lines, stderr + string(stdout), err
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
}

// eslintRun runs the project's ESLint in a folder and gives what it printed on each stream.
func eslintRun(dir, project string, args ...string) ([]byte, string, error) {
	cmd := exec.Command(filepath.Join(project, "node_modules", ".bin", "eslint"), append([]string{"--format", "json"}, args...)...)
	cmd.Dir = dir
	var stderr strings.Builder
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	return stdout, stderr.String(), err
}

// tailwindProject is the plugin's program and a project with the matrix's locked packages, with a writer of its files.
func tailwindProject(t *testing.T) (program, project string, write func(name, text string)) {
	t.Helper()
	program = filepath.Join(t.TempDir(), "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if text, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	project = t.TempDir()
	write = func(name, text string) {
		t.Helper()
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
	return program, project, write
}

// TestAMissingStylesheetLeavesTheOtherRulesJudging: where a stylesheet is not there, the built file loads, each rule
// that names it reports every file as not judged, and every other rule judges. Where it is there, the plugin is as its
// package gives it. Risk: one missing file stops every rule, a rule judges by Tailwind's default theme, or a run is
// clean that judged no class.
func TestAMissingStylesheetLeavesTheOtherRulesJudging(t *testing.T) {
	program, project, write := tailwindProject(t)
	const target, own = ".gragas/presets/eslint/eslint.config.mjs", "eslint.config.mjs"
	tailwind := map[string]wire.Severity{
		"enforce-logical-properties":     wire.SeverityError,
		"no-conflicting-classes":         wire.SeverityError,
		"no-unknown-classes":             wire.SeverityWarning,
		"no-duplicate-classes":           wire.SeverityWarning,
		"enforce-consistent-class-order": wire.SeverityWarning,
	}
	rules := slices.Sorted(maps.Keys(tailwind))
	entry := func(key, id string, severity wire.Severity, options string) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{id}},
			Files: []string{"**/*.ts", "**/*.tsx"}, Exempt: []string{}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	build := func(packages ...wire.BuildPackage) {
		var built wire.BuildResponse
		call(t, program, "build", wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", Packages: packages,
			VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
			LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}, &built)
		write(target, built.Files[0].Text)
	}
	tailwindAt := func(entryPoint string) []wire.BuildEntry {
		var entries []wire.BuildEntry
		for _, rule := range rules {
			entries = append(entries, entry("better-tailwindcss/"+rule, rule, tailwind[rule], `{"entryPoint":"`+entryPoint+`"}`))
		}
		return entries
	}
	config := func(more ...string) {
		text := "import g from \"./" + target + "\";\n"
		if strings.Contains(strings.Join(more, ""), "theirs") {
			text += "import theirs from \"eslint-plugin-better-tailwindcss\";\n"
		}
		write(own, text+"export default [...g"+strings.Join(append([]string{""}, more...), ", ")+"];\n")
	}
	// run gives the exit code, each file's messages as "rule: words", and all the run printed
	run := func(args ...string) (int, map[string][]string, string) {
		stdout, stderr, err := eslintRun(project, project, args...)
		code := 0
		if exit := (*exec.ExitError)(nil); errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		var printed []struct {
			FilePath string `json:"filePath"`
			Messages []struct {
				RuleID  string `json:"ruleId"`
				Message string `json:"message"`
			} `json:"messages"`
		}
		got := map[string][]string{}
		if json.Unmarshal(stdout, &printed) == nil {
			for _, f := range printed {
				name := filepath.Base(f.FilePath)
				got[name] = []string{}
				for _, m := range f.Messages {
					got[name] = append(got[name], strings.TrimPrefix(m.RuleID, "better-tailwindcss/")+": "+m.Message)
				}
				slices.Sort(got[name])
			}
		}
		return code, got, stderr + string(stdout)
	}
	named := func(messages []string) []string {
		var out []string
		for _, m := range messages {
			rule, _, _ := strings.Cut(m, ":")
			out = append(out, rule)
		}
		return slices.Compact(out)
	}
	notJudged := func(which string) []string {
		var out []string
		for _, rule := range rules {
			out = append(out, rule+": not judged: "+which+" is not there")
		}
		return out
	}

	build(wire.BuildPackage{Tags: []string{}, Entries: append(tailwindAt("styles/app.css"), entry("no-var", "vars", wire.SeverityError, ""))})
	sheet := filepath.Join(project, "styles", "app.css")
	there := func() { write("styles/app.css", "@import \"tailwindcss\";\n") }
	gone := func() {
		if err := os.Remove(sheet); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	there()
	write("src/bad.tsx", "export const a = <div className=\"ml-4 block flex p-2 p-2 from-nowhere\" />;\n")
	write("src/good.tsx", "export const a = <div className=\"flex\" />;\n")
	write("src/var.ts", "export var a = 1;\n")
	const registered = `{ files: ["**/*.tsx"], plugins: { "better-tailwindcss": theirs } }`

	// there: each rule judges, also where the project registers the plugin itself
	for _, more := range [][]string{nil, {registered}} {
		config(more...)
		code, got, said := run("src")
		if code != 1 || !slices.Equal(named(got["bad.tsx"]), rules) || len(got["good.tsx"]) != 0 {
			t.Errorf("stylesheet there, %d lines of the project's: exit %d, %v\n%s", len(more), code, got, said)
		}
	}

	// not there, and a folder in its place
	for name, place := range map[string]func(){
		"gone": gone,
		"a folder": func() {
			gone()
			if err := os.MkdirAll(sheet, 0o755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		place()
		for _, more := range [][]string{nil, {registered}} {
			config(more...)
			code, got, said := run("src")
			want := notJudged(`the stylesheet "styles/app.css"`)
			if code != 1 || !slices.Equal(got["bad.tsx"], want) || !slices.Equal(got["good.tsx"], want) ||
				!slices.Equal(named(got["var.ts"]), append(slices.Clone(rules), "no-var")) {
				t.Errorf("stylesheet %s, %d lines of the project's: exit %d, %v\n%s", name, len(more), code, got, said)
			}
		}
	}
	// --fix takes no comment of the project's: each one that disables a rule still covers a report
	gone()
	config()
	const commented = "// eslint-disable-next-line better-tailwindcss/no-unknown-classes\n" +
		"export const a = <div className=\"from-nowhere\" />;\n" +
		"export const b = <div className=\"also-nowhere\" />; // eslint-disable-line better-tailwindcss/no-unknown-classes\n" +
		"/* eslint-disable better-tailwindcss/no-unknown-classes -- all below */\n" +
		"export const c = <div className=\"third-nowhere\" />;\n"
	write("src/commented.tsx", commented)
	_, got, said := run("--fix", "src/commented.tsx")
	after, err := os.ReadFile(filepath.Join(project, "src", "commented.tsx"))
	if err != nil || string(after) != commented || !slices.Equal(named(got["commented.tsx"]), rules) {
		t.Errorf("--fix with no stylesheet: %v, %v, the file is now\n%s\n%s", err, got, after, said)
	}
	// a comment for another rule brings no second report, and is still called unused
	write("src/other.tsx", "// eslint-disable-next-line no-var\nexport const a = 1;\n")
	_, got, said = run("src/other.tsx")
	if len(got["other.tsx"]) != len(rules)+1 {
		t.Errorf("a comment for another rule: %v\n%s", got, said)
	}
	if code, _, said := run("--print-config", "src/good.tsx"); code != 0 {
		t.Errorf("--print-config with no stylesheet: exit %d\n%s", code, said)
	}

	// a cached verdict is not kept past the stylesheet's removal
	there()
	if code, got, said := run("--cache", "src/good.tsx"); code != 0 {
		t.Errorf("--cache, stylesheet there: exit %d, %v\n%s", code, got, said)
	}
	gone()
	if code, got, said := run("--cache", "src/good.tsx"); code != 1 {
		t.Errorf("--cache, stylesheet gone: exit %d, %v\n%s", code, got, said)
	}

	// warnings alone end 0, and 1 where the project holds one at error
	const noErrors = `{ rules: { "better-tailwindcss/enforce-logical-properties": "off", "better-tailwindcss/no-conflicting-classes": "off" } }`
	config(noErrors)
	if code, got, said := run("src/good.tsx"); code != 0 || len(got["good.tsx"]) != 3 {
		t.Errorf("warnings alone: exit %d, %v\n%s", code, got, said)
	}
	if code, _, said := run("--max-warnings", "0", "src/good.tsx"); code != 1 {
		t.Errorf("warnings alone with --max-warnings 0: exit %d\n%s", code, said)
	}
	if code, got, said := run("--quiet", "src/good.tsx"); code != 0 || len(got["good.tsx"]) != 0 {
		t.Errorf("warnings alone with --quiet: exit %d, %v\n%s", code, got, said)
	}
	config(noErrors, `{ files: ["**/*.tsx"], rules: { "better-tailwindcss/no-unknown-classes": "error" } }`)
	if code, got, said := run("src/good.tsx"); code != 1 {
		t.Errorf("a warning the project holds at error: exit %d, %v\n%s", code, got, said)
	}

	// a stylesheet the project names itself, which is there, is judged by
	write("styles/other.css", "@import \"tailwindcss\";\n")
	config(`{ files: ["**/*.tsx"], rules: { "better-tailwindcss/no-unknown-classes": ["warn", { entryPoint: "styles/other.css" }] } }`)
	if _, got, said := run("src/bad.tsx"); !slices.ContainsFunc(got["bad.tsx"], func(m string) bool {
		return strings.HasPrefix(m, "no-unknown-classes: ") && strings.Contains(m, "from-nowhere")
	}) {
		t.Errorf("the project's own stylesheet is not judged by: %v\n%s", got, said)
	}

	// a .css file handed to eslint beside a linted one is read as linted; alone it is not
	there()
	config()
	for files, want := range map[string]bool{"src/good.tsx styles/app.css": true, "styles/app.css": false} {
		code, _, said := run(strings.Fields(files)...)
		var found wire.FindingsResponse
		call(t, program, "findings", wire.FindingsRequest{Fixtures: strings.Fields(files), Gathered: wire.Gathered{ToolVersion: "10.16.0", Scratch: project,
			Config: []wire.Config{{Path: own}}, Have: []wire.Result{{Kind: wire.KindRun, Exit: &code, Files: []wire.File{}, Stdout: &wire.Bytes{Data: []byte(said)}}}}}, &found)
		if found.Ran != want || len(found.Findings) != 0 {
			t.Errorf("%s: %+v\n%s", files, found, said)
		}
	}

	// two packages: the one whose stylesheet is there is judged, and an absolute path is not printed
	web, docs := tailwindAt("apps/web/app.css"), tailwindAt(filepath.ToSlash(filepath.Join(project, "apps/docs/app.css")))
	// an entry's files are written from the repository's root
	for folder, entries := range map[string][]wire.BuildEntry{"apps/web": web, "apps/docs": docs} {
		for i := range entries {
			entries[i].Files = []string{folder + "/**/*.tsx"}
		}
	}
	build(wire.BuildPackage{Folder: "apps/web", Tags: []string{}, Entries: web}, wire.BuildPackage{Folder: "apps/docs", Tags: []string{}, Entries: docs})
	write("apps/web/app.css", "@import \"tailwindcss\";\n")
	write("apps/web/good.tsx", "export const a = <div className=\"flex\" />;\n")
	write("apps/docs/page.tsx", "export const a = <div className=\"flex\" />;\n")
	config()
	code, got, said := run("apps")
	if code != 1 || len(got["good.tsx"]) != 0 || !slices.Equal(got["page.tsx"], notJudged("the stylesheet its options name")) {
		t.Errorf("two packages, one stylesheet gone: exit %d, %v\n%s", code, got, said)
	}
}
