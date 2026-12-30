package npmcheck

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ask sends one operation to the plugin's program and reads what it answers ok.
func ask(t *testing.T, program, op string, body, into any) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(wire.Request{Contract: 4, Features: []string{}, Op: op, Body: b})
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
		OK    json.RawMessage
		Error json.RawMessage
	}
	if err := json.Unmarshal(answer, &resp); err != nil || resp.OK == nil {
		t.Fatalf("%s answered %s (%v)", op, answer, err)
	}
	if err := json.Unmarshal(resp.OK, into); err != nil {
		t.Fatal(err)
	}
}

// TestAFindingsRunOfTheBuiltFile: the plugin's program plans a run whose config is the built file of one rule for every
// file and one for a theme folder, the locked Stylelint does each step, and findings reads it. Risk: the rule of the
// folder does not run, or runs outside it.
func TestAFindingsRunOfTheBuiltFile(t *testing.T) {
	bin, home := stylelint(t)
	program := filepath.Join(t.TempDir(), "plugin.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	call := func(op string, body, into any) {
		t.Helper()
		ask(t, program, op, body, into)
	}

	entry := func(key, rule string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}},
			Files: append([]string{}, files...), Exempt: []string{}}
	}
	var request struct{ Body wire.BuildRequest }
	read(t, filepath.Join("..", "4.1.0", "testdata", "cases", "31-build", "request.json"), &request)
	request.Body.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry("color-no-hex", "r.1"), entry("length-zero-no-unit", "r.2", "theme/**")}}}
	var built wire.BuildResponse
	call("build", request.Body, &built)
	dir, err := confine.Final(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const name, source = "stylelint.config.mjs", "a { color: #fff; width: 0px; }\n"
	text := built.Files[0].Text
	write(t, filepath.Join(dir, name), text)
	fixtures := []string{"a.css", "theme/a.css"}
	for _, f := range fixtures {
		write(t, filepath.Join(dir, f), source)
	}
	gathered := wire.Gathered{ToolVersion: recorded, Scratch: dir, Config: []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}}, Have: []wire.Result{}}
	for round := 0; ; round++ {
		var plan wire.PlanResponse
		call("plan", wire.PlanRequest{Gathered: gathered, For: wire.ForRun, Target: "source", Round: round, Fixtures: fixtures}, &plan)
		for i, step := range plan.Steps {
			for _, f := range step.Run.Place {
				write(t, filepath.Join(dir, f.Path), string(f.Data.Data))
			}
			args := []string{bin}
			for _, a := range step.Run.Argv {
				args = append(args, strings.ReplaceAll(a, "{scratch}", dir))
			}
			code, stdout, all := run(t, dir, home, "node", args...)
			cut := false
			result := wire.Result{Round: round, Step: i, Kind: wire.KindRun, Exit: &code, Cut: &cut, Files: []wire.File{},
				Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(strings.TrimPrefix(all, stdout))}}
			for _, c := range step.Run.Collect {
				if b, err := os.ReadFile(filepath.Join(dir, c)); err == nil {
					result.Files = append(result.Files, wire.File{Path: c, Data: wire.Bytes{Data: b}})
				}
			}
			gathered.Have = append(gathered.Have, result)
		}
		if plan.Final {
			break
		}
		if round > 2 {
			t.Fatal("the plan is never final")
		}
	}
	var got wire.FindingsResponse
	call("findings", wire.FindingsRequest{ToolVersion: recorded, Scratch: dir, Config: gathered.Config, Have: gathered.Have, Fixtures: fixtures}, &got)
	var keys []string
	for _, f := range got.Findings {
		keys = append(keys, f.Path+" "+f.Key)
	}
	slices.Sort(keys)
	want := []string{"a.css color-no-hex", "theme/a.css color-no-hex", "theme/a.css length-zero-no-unit"}
	if !got.Ran || !slices.Equal(keys, want) {
		t.Fatalf("ran=%v why=%q findings=%v, want %v", got.Ran, got.Why, keys, want)
	}
}
