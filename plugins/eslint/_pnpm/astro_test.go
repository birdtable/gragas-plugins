package pnpmcheck

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const page = `---
interface Props { title: string }
const { title } = Astro.props as Props;
var n = 1;
// eslint-disable-next-line no-var
var m = 2;
---
<script is:inline>var inScript = 1;</script>
<p>{title == n ? m : 0}</p>
{/* eslint-disable-next-line eqeqeq */}
<p>{title == n}</p>
<!-- eslint-disable-next-line eqeqeq -->
<p>{title == n}</p>
`

// TestESLintReadsAnAstroFileWithTheBuiltFile: what an entry for .astro files says is found there, is:inline among it,
// and in no other file, and every comment ESLint obeys there is one the plugin lists.
func TestESLintReadsAnAstroFileWithTheBuiltFile(t *testing.T) {
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, program := t.TempDir(), filepath.Join(t.TempDir(), "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	if err := os.CopyFS(project, os.DirFS("matrix")); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) []byte {
		cmd := exec.Command(name, args...)
		cmd.Dir = project
		cmd.Env = childEnv("HOME="+home, "USERPROFILE="+home, "NODE_AUTH_TOKEN=", "npm_config_cache="+filepath.Join(home, "cache"))
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if exit, ok := err.(*exec.ExitError); err != nil && (!ok || exit.ExitCode() != 1) {
			t.Fatalf("%s %s: %v\n%s%s", name, strings.Join(args, " "), err, out, stderr.String())
		}
		return out
	}
	run("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")

	entry := func(key, value string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{"r"}},
			Files: []string{"**/*.astro"}, Exempt: []string{}}
	}
	var built wire.BuildResponse
	call(t, program, "build", wire.BuildRequest{
		ToolVersion: "10.16.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{
			entry("no-var", ""), entry("eqeqeq", ""),
			entry("no-restricted-syntax", `"JSXAttribute[name.namespace.name='is'][name.name.name='inline']"`),
		}}},
	}, &built)
	for path, text := range map[string]string{built.Files[0].Path: built.Files[0].Text, "src/page.astro": page, "src/other.ts": "var a = 1;\nexport { a };\n"} {
		full := filepath.Join(project, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var printed []struct {
		Messages []struct {
			RuleID, Message string
			Line            int
		}
	}
	out := run(filepath.Join(project, "node_modules", ".bin", "eslint"), "--config", built.Files[0].Path, "--format", "json", "src")
	if err := json.Unmarshal(out, &printed); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	var found []string
	for _, f := range printed {
		for _, m := range f.Messages {
			found = append(found, fmt.Sprintf("%d %s", m.Line, m.RuleID))
		}
	}
	slices.Sort(found)
	var comments wire.CommentsResponse
	call(t, program, "comments", wire.CommentsRequest{ToolVersion: "10.16.0", Files: []wire.File{{Path: "src/page.astro", Data: wire.Bytes{Data: []byte(page)}}}}, &comments)
	// The script block is not linted, and the two comments ESLint obeys take line 6 and line 11, not the HTML one's line 13.
	if want := []string{"13 eqeqeq", "4 no-var", "8 no-restricted-syntax", "9 eqeqeq"}; !slices.Equal(found, want) {
		t.Errorf("ESLint found %q, want %q", found, want)
	}
	var listed []int
	for _, c := range comments.Comments {
		listed = append(listed, c.Line)
	}
	if !slices.Equal(listed, []int{5, 10}) {
		t.Errorf("the comments listed are at %v, want 5 and 10", listed)
	}
	compareAstro(t, project, program, built.Files[0].Text)
}

// compareAstro runs the plan's own steps with the real ESLint and holds compare to what it prints: a config that keeps
// the built file is covered, one that switches a rule off for .astro files is weaker there, one that names none holds
// none of the entries, and the read of the first names the .astro files as not looked at.
func compareAstro(t *testing.T, project, program, built string) {
	t.Helper()
	const target = ".gragas/presets/eslint/eslint.config.mjs"
	write := func(path, text string) {
		full := filepath.Join(project, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(target, built)
	gather := func(name, text string) wire.Gathered {
		write(name, text)
		return gathered(t, program, project, built, name, text)
	}
	packages := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{}}}
	for _, key := range []string{"no-var", "eqeqeq"} {
		packages[0].Entries = append(packages[0].Entries, wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{key}},
			Files: []string{"**/*.astro"}, Exempt: []string{}})
	}
	ofBuilt := gather(target, built)
	kept := "import g from \"./" + target + "\";\n\nexport default [...g];\n"
	for name, c := range map[string]struct {
		config string
		want   []string
	}{
		"kept": {kept, []string{"eqeqeq covered", "no-var covered"}},
		"off":  {strings.Replace(kept, "[...g]", `[...g, { files: ["**/*.astro"], rules: { "no-var": "off" } }]`, 1), []string{"eqeqeq covered", "no-var weaker", "no-var weaker"}},
		"own parser": {"import tseslint from \"typescript-eslint\";\nimport astroParser from \"astro-eslint-parser\";\n" + strings.Replace(kept, "[...g]",
			`[...g, { files: ["**/*.astro"], languageOptions: { parser: astroParser, parserOptions: { parser: tseslint.parser, extraFileExtensions: [".astro"], sourceType: "module" } } }]`, 1),
			[]string{"eqeqeq covered", "no-var covered"}},
		"silent": {"export default [{ files: [\"**/*.js\"], rules: { \"no-var\": \"error\" } }];\n", []string{"eqeqeq missing", "no-var missing"}},
	} {
		of := gather("eslint.config.mjs", c.config)
		var out wire.CompareResponse
		call(t, program, "compare", wire.CompareRequest{ToolVersion: "10.16.0", Packages: packages,
			Built: []wire.File{{Path: target, Data: wire.Bytes{Data: []byte(built)}}}, BuiltResults: ofBuilt.Have,
			Own: []wire.File{{Path: "eslint.config.mjs", Data: wire.Bytes{Data: []byte(c.config)}}}, Results: of.Have}, &out)
		var got []string
		for _, l := range out.Lines {
			rule := l.Rule
			if l.Verdict == "extra" {
				// the line of a setting of ESLint's own, which every print holds, names no rule
				continue
			}
			got = append(got, rule+" "+string(l.Verdict))
		}
		for _, m := range out.Missing {
			got = append(got, m.Rule+" missing")
		}
		slices.Sort(got)
		slices.Sort(c.want)
		t.Logf("%s lines: %+v", name, out.Lines)
		if !slices.Equal(got, c.want) || len(out.Unread) > 0 {
			t.Errorf("%s: %q, want %q; unread %+v, unseen %+v", name, got, c.want, out.Unread, out.Unseen)
		}
		if name == "kept" {
			var read wire.EntriesResponse
			call(t, program, "entries", wire.EntriesRequest{Gathered: of, Target: "source"}, &read)
			t.Logf("the read of the kept config: %d entries, unseen %+v", len(read.Entries), out.Unseen)
			// the read takes no rule from a print of an .astro file, and says so rather than nothing
			if !slices.ContainsFunc(read.Entries, func(e wire.Entry) bool {
				return e.Key == "scope.notLookedAt" && strings.Contains(string(e.Options), `"**/*.astro"`)
			}) {
				t.Errorf("the read says nothing of the .astro files: %+v", read.Entries)
			}
		}
	}
}

// gathered runs the plan for the config of this name as the gate does, with the real ESLint of the project.
func gathered(t *testing.T, program, project, built, name, text string) wire.Gathered {
	t.Helper()
	gathered := wire.Gathered{ToolVersion: "10.16.0", Config: []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}}, Have: []wire.Result{}, Scratch: project}
	for round := 0; round < 8; round++ {
		var plan wire.PlanResponse
		call(t, program, "plan", wire.PlanRequest{Gathered: gathered, For: wire.ForConfig, Target: "source", Round: round}, &plan)
		for i, step := range plan.Steps {
			result := wire.Result{Round: round, Step: i, Files: []wire.File{}}
			if step.Read != nil {
				result.Kind, result.Files = wire.KindRead, []wire.File{{Path: step.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}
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
				if err != nil {
					t.Fatalf("%q: %v\n%s", argv, err, out)
				}
				zero := 0
				result.Kind, result.Exit, result.Stdout = wire.KindRun, &zero, &wire.Bytes{Data: out}
			}
			gathered.Have = append(gathered.Have, result)
		}
		if plan.Final {
			return gathered
		}
	}
	t.Fatal("the plan is never final")
	return gathered
}
