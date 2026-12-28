package pnpmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnUntouchedProjectIsCoveredInEveryRule: the plugin builds every entry of testdata/bindings, the project takes the
// file in and sets nothing of its own, and compare over the real ESLint's prints says covered of every rule and nothing
// else. The packages are those of matrix/package-lock.json.
func TestAnUntouchedProjectIsCoveredInEveryRule(t *testing.T) {
	recorded, err := os.ReadFile(filepath.Join("..", "5.1.1", "testdata", "bindings", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var request struct{ Body wire.BuildRequest }
	if err := json.Unmarshal(recorded, &request); err != nil {
		t.Fatal(err)
	}
	build := request.Body
	project, home, program := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "eslint.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	if err := os.CopyFS(project, os.DirFS("matrix")); err != nil {
		t.Fatal(err)
	}
	run := func(name string, args ...string) []byte {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Dir = project
		cmd.Env = childEnv("HOME="+home, "USERPROFILE="+home, "NODE_AUTH_TOKEN=", "npm_config_cache="+filepath.Join(home, "cache"))
		var stderr strings.Builder
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s%s", name, strings.Join(args, " "), err, out, stderr.String())
		}
		return out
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
	// --legacy-peer-deps: the waiver the preset's own note names, for eslint-plugin-react.
	run("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")

	var built wire.BuildResponse
	call(t, program, "build", build, &built)
	if len(built.Files) != 1 || len(built.Lines) != 1 || built.Lines[0].Form != wire.FormModule {
		t.Fatalf("build = %+v", built.Lines)
	}
	write(strings.TrimPrefix(built.Lines[0].Target, "./"), []byte(built.Files[0].Text))
	config := []byte("import preset from \"" + built.Lines[0].Target + "\";\n\nexport default [...preset];\n")
	write(built.Lines[0].File, config)
	own := wire.File{Path: built.Lines[0].File, Data: wire.Bytes{Data: config}}

	gathered := wire.Gathered{ToolVersion: build.ToolVersion, Config: []wire.Config{{Path: own.Path, Data: &own.Data}}, Have: []wire.Result{}}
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
				argv := []string{filepath.Join("node_modules", "eslint", "bin", "eslint.js")}
				for _, a := range step.Run.Argv {
					argv = append(argv, strings.ReplaceAll(a, "{scratch}", project))
				}
				zero := 0
				result.Kind, result.Exit, result.Stdout = wire.KindRun, &zero, &wire.Bytes{Data: run("node", argv...)}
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

	var got struct {
		Lines []struct {
			Rule, Verdict string
			Ours, Theirs  json.RawMessage
		}
		Missing, Unread []json.RawMessage
	}
	call(t, program, "compare", wire.CompareRequest{
		ToolVersion: build.ToolVersion, Packages: build.Packages, Built: []wire.File{{Path: built.Files[0].Path, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}, Own: []wire.File{own}, Results: gathered.Have,
	}, &got)
	if len(got.Missing) != 0 || len(got.Unread) != 0 {
		t.Errorf("missing %s, unread %s", got.Missing, got.Unread)
	}
	covered := map[string]bool{}
	for _, l := range got.Lines {
		if l.Verdict != "covered" {
			t.Errorf("%q is %s: ours %s, theirs %s", l.Rule, l.Verdict, l.Ours, l.Theirs)
		}
		covered[l.Rule] = true
	}
	entries := 0
	for _, p := range build.Packages {
		for _, e := range p.Entries {
			entries++
			for _, rule := range e.Rules {
				if !e.Off && !covered[rule] {
					t.Errorf("%s: no line is of the rule %s", e.Key, rule)
				}
			}
		}
	}
	if entries < 160 {
		t.Errorf("the request holds %d entries", entries)
	}
}
