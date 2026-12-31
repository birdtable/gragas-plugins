package pnpmcheck

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// call sends one operation to the plugin's program, as the engine does, and decodes its answer into out.
func call(t *testing.T, program string, op string, body, out any) {
	t.Helper()
	request, err := json.Marshal(map[string]any{"contract": 4, "features": []string{}, "op": op, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program)
	cmd.Stdin = bytes.NewReader(request)
	answer, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", op, err)
	}
	var resp struct {
		Ok    json.RawMessage
		Error json.RawMessage
	}
	if err := json.Unmarshal(answer, &resp); err != nil || resp.Error != nil || json.Unmarshal(resp.Ok, out) != nil {
		t.Fatalf("%s answered %s (%v)", op, answer, err)
	}
}

// TestAProjectThatDidWhatBuildSaidHasTheBuiltRulesInItsEntries: the plugin builds, the project places the file and
// takes it in by the line build gives, and then the real tool reports a built rule and the entries read over the real
// tool's prints lists the built rules.
func TestAProjectThatDidWhatBuildSaidHasTheBuiltRulesInItsEntries(t *testing.T) {
	project, home, program := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	write := func(path string, b []byte) {
		t.Helper()
		full := filepath.Join(project, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".npmrc", "package.json", "pnpm-lock.yaml", "bad.js"} {
		b, err := os.ReadFile(filepath.Join("fixture", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, b)
	}

	keys := []string{"no-var", "@typescript-eslint/no-array-constructor"}
	pkg := wire.BuildPackage{Tags: []string{}}
	for _, key := range keys {
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{
			PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}},
			Files:       []string{}, Exempt: []string{},
		})
	}
	var built wire.BuildResponse
	call(t, program, "build", wire.BuildRequest{
		ToolVersion: "10.13.0", VersionFrom: wire.VersionManifest, Packages: []wire.BuildPackage{pkg},
		Inputs: []wire.File{}, Places: map[string]wire.Value{}, Own: []wire.File{},
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{},
	}, &built)
	if len(built.Files) == 0 || len(built.Lines) != 1 {
		t.Fatalf("build = %+v", built)
	}
	write(strings.TrimPrefix(built.Lines[0].Target, "./"), []byte(built.Files[0].Text))
	if built.Lines[0].Form != wire.FormModule {
		t.Fatalf("the line = %+v", built.Lines[0])
	}
	config := []byte("import preset from \"" + built.Lines[0].Target + "\";\n\nexport default [...preset];\n")
	write(built.Lines[0].File, config)
	if code, out := pnpm(t, project, home, "install", "--frozen-lockfile"); code != 0 {
		t.Fatalf("pnpm install --frozen-lockfile exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.js"); code != 1 || !strings.Contains(out, keys[1]) {
		t.Fatalf("eslint with the line exited %d, and wants 1 with the rule named:\n%s", code, out)
	}

	// vendored code and a Python environment are not the project's source
	write("vendor/lib/copied.js", []byte("var a = 1;\n"))
	write("tools/.venv/lib/copied.js", []byte("var a = 1;\n"))
	if code, out := pnpm(t, project, home, "exec", "eslint", "."); code != 1 || !strings.Contains(out, "bad.js") || strings.Contains(out, "copied.js") {
		t.Errorf("eslint of the whole project exited %d, and wants 1 with nothing of vendor or .venv:\n%s", code, out)
	}

	gathered := wire.Gathered{ToolVersion: "10.13.0", Config: []wire.Config{{Path: built.Lines[0].File, Data: &wire.Bytes{Data: config}}}, Have: []wire.Result{}}
	for round := 0; ; round++ {
		var plan wire.PlanResponse
		call(t, program, "plan", wire.PlanRequest{Gathered: gathered, For: wire.ForConfig, Target: "source", Round: round}, &plan)
		for i, step := range plan.Steps {
			result := wire.Result{Round: round, Step: i, Files: []wire.File{}}
			if step.Read != nil {
				b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(step.Read.Glob)))
				if err != nil {
					t.Fatal(err)
				}
				result.Kind, result.Files = wire.KindRead, []wire.File{{Path: step.Read.Glob, Data: wire.Bytes{Data: b}}}
			} else {
				for _, f := range step.Run.Place {
					write(f.Path, f.Data.Data)
				}
				// the engine's scratch folder is the project here, which holds the config and the built file in their places
				argv := []string{"pnpm", "exec", step.Run.Program}
				for _, a := range step.Run.Argv {
					argv = append(argv, strings.ReplaceAll(a, "{scratch}", project))
				}
				cmd := exec.Command("corepack", argv...)
				cmd.Dir = project
				cmd.Env = childEnv("HOME="+home, "USERPROFILE="+home, "COREPACK_HOME="+filepath.Join(home, "corepack"),
					"COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "COREPACK_ENABLE_AUTO_PIN=0", "CI=true", "NODE_AUTH_TOKEN=", "npm_config_store_dir="+filepath.Join(home, "store"))
				out, err := cmd.Output()
				if err != nil {
					t.Fatalf("%v: %v\n%s", argv, err, out)
				}
				zero := 0
				result.Kind, result.Exit, result.Stdout = wire.KindRun, &zero, &wire.Bytes{Data: out}
			}
			gathered.Have = append(gathered.Have, result)
		}
		if plan.Final {
			break
		}
		if round > 8 {
			t.Fatal("the plan is never final")
		}
	}
	var read wire.EntriesResponse
	call(t, program, "entries", wire.EntriesRequest{Gathered: gathered, Target: "source"}, &read)
	for _, key := range keys {
		found := false
		for _, e := range read.Entries {
			found = found || (e.Key == key && e.On && e.Severity == wire.SeverityError)
		}
		if !found {
			t.Errorf("entries lack the built rule %s: %+v", key, read.Entries)
		}
	}
}
