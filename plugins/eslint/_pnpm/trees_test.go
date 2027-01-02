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

// TestTheNameChecksFireOnATreeAndOnlyThere: a rule on a file's or a folder's name has no good and bad file that
// differ in their text, so its pair is a tree of files at their own paths, which the manifest says the plugin runs.
// Each side is run as gragas runs a pair: the plan's argv over every file of the tree, and the findings read.
func TestTheNameChecksFireOnATreeAndOnlyThere(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "5.2.1", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Needs     []string `json:"needs"`
		PairTrees bool     `json:"pair_trees"`
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	if !manifest.PairTrees || !slices.Contains(manifest.Needs, "pair-trees") {
		t.Errorf("the manifest runs no tree: pair_trees %v, needs %v", manifest.PairTrees, manifest.Needs)
	}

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
		out, err := cmd.Output()
		// ESLint exits 1 where it reports an error
		if exit, ok := err.(*exec.ExitError); err != nil && (!ok || exit.ExitCode() != 1) {
			t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
		}
		return out
	}
	run("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")

	for _, check := range []struct {
		key, options, good, bad string
	}{
		{"check-file/filename-naming-convention", `{"**/*.ts":"KEBAB_CASE"}`, "src/user-profile.ts", "src/UserProfile.ts"},
		{"check-file/folder-naming-convention", `{"src/**/":"KEBAB_CASE"}`, "src/user-profile/index.ts", "src/UserProfile/index.ts"},
	} {
		var built wire.BuildResponse
		call(t, program, "build", wire.BuildRequest{
			ToolVersion: "10.16.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
			LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
				PresetEntry: wire.PresetEntry{Key: check.key, Target: "source", Severity: wire.SeverityError, Options: wire.Value(check.options), Rules: []string{"r"}},
				Files:       []string{}, Exempt: []string{},
			}}}},
		}, &built)
		config := []wire.Config{{Path: built.Files[0].Path, Data: &wire.Bytes{Data: []byte(built.Files[0].Text)}}}
		if err := os.WriteFile(filepath.Join(project, built.Files[0].Path), config[0].Data.Data, 0o644); err != nil {
			t.Fatal(err)
		}
		for side, file := range map[string]string{"good": check.good, "bad": check.bad} {
			if err := os.RemoveAll(filepath.Join(project, "src")); err != nil {
				t.Fatal(err)
			}
			// a second file beside it, as a tree has, which no rule here says anything of
			fixtures := []string{"src/other-part/a.ts", file}
			for _, f := range fixtures {
				full := filepath.Join(project, filepath.FromSlash(f))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte("export const a = 1;\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			gathered := wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: []wire.Result{}, Scratch: project}
			var plan wire.PlanResponse
			call(t, program, "plan", wire.PlanRequest{Gathered: gathered, For: wire.ForRun, Target: "source", Fixtures: fixtures}, &plan)
			if len(plan.Steps) != 1 || plan.Steps[0].Run == nil {
				t.Fatalf("plan = %+v", plan)
			}
			step := plan.Steps[0].Run
			for _, f := range step.Place {
				full := filepath.Join(project, filepath.FromSlash(f.Path))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, f.Data.Data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			var argv []string
			for _, a := range step.Argv {
				argv = append(argv, strings.ReplaceAll(strings.ReplaceAll(a, "{config}", built.Files[0].Path), "{scratch}", project))
			}
			out := run(filepath.Join(project, "node_modules", ".bin", step.Program), argv...)
			zero := 0
			if side == "bad" {
				zero = 1
			}
			var got wire.FindingsResponse
			call(t, program, "findings", wire.FindingsRequest{
				ToolVersion: "10.16.0", Scratch: project, Config: config, ConfigPath: built.Files[0].Path, Fixtures: fixtures,
				Have: []wire.Result{{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: out}, Files: []wire.File{}}},
			}, &got)
			var found []string
			for _, f := range got.Findings {
				found = append(found, f.Key+" "+f.Path)
			}
			var want []string
			if side == "bad" {
				want = []string{check.key + " " + file}
			}
			if !got.Ran || !slices.Equal(found, want) {
				t.Errorf("%s, %s side: ran %v (%s), findings %q, want %q", check.key, side, got.Ran, got.Why, found, want)
			}
		}
	}
}
