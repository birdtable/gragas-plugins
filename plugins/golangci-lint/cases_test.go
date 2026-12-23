package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var update = flag.Bool("update", false, "write testdata/cases from the plugin's answers; a person reads the diff")

// kase is one case of testdata/cases: a request, and the response the plugin gives to it. Its role is read from the
// response: an ok is a case the plugin serves, an error is one it refuses.
type kase struct {
	name, op string
	body     any
}

const linters = `{"Enabled":[{"Name":"govet"},{"Name":"errcheck"}],"Disabled":[{"Name":"revive"}]}`

func gathered(have []wire.Result, cs ...wire.Config) wire.Gathered {
	return wire.Gathered{ToolVersion: "2.15.0", Config: append([]wire.Config{}, cs...), Have: append([]wire.Result{}, have...)}
}

func cases() []kase {
	run := wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(linters)}, Exit: new(int), Stderr: &wire.Bytes{Data: []byte{}}, Cut: new(bool), Files: []wire.File{}}
	pl := func(round int, g wire.Gathered) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: wire.ForConfig, Target: "source", Round: round}
	}
	custom := "linters:\n  settings:\n    custom:\n      mine:\n        type: module\n"
	return []kase{
		{"3-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", "version: \"2\"\n")))},
		{"4-plan", "plan", pl(0, gathered(nil))},
		{"5-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", custom)))},
		{"6-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", "linters:\n  a: 1\nLinters:\n  b: 2\n")))},
		{"7-plan", "plan", pl(0, gathered(nil, cfg(".golangci.toml", "a = 1\n")))},
		{"8-plan", "plan", pl(0, gathered(nil, wire.Config{Path: ".golangci.yml"}))},
		{"9-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Result{run}, cfg(".golangci.yml", "linters:\n  settings:\n    Revive:\n      rules: []\n")), Target: "source"}},
		{"10-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, cfg(".golangci.yml", "linters:\n  default: standard\n  enable: [revive]\n")), Target: "source"}},
		{"12-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: noSettings(), Entries: []wire.PresetEntry{
			{Key: "govet", Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(`true`), Options: json.RawMessage(`[1]`), Rules: []string{"go.govet.1"}}}}},
		{"11-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`), Entries: []wire.PresetEntry{
			{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			{Key: "gocritic", Target: "source", Severity: wire.SeverityWarning, Trial: true, Rules: []string{"go.err.2"}},
			{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.deps.1"}}}}},
		// A linter bound by several rules, in the one entry the engine sends for it: its comment
		// names all six, the ids depguard carries in gragas's committed .golangci.yml. The linter is gocritic, which the
		// recorded run has on, as C23 reads a preset back through that run and matches an entry by its key alone
		// (depguard's own case, and a key in two entries, are preset_test.go's).
		{"17-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`), Entries: []wire.PresetEntry{
			{Key: "gocritic", Target: "source", Severity: wire.SeverityError, Rules: []string{"tests.doubles.2", "arch.shared.7", "go.style.5", "arch.ports.11", "cli.look.1", "arch.ports.24"}},
			{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.deps.1"}}}}},
		// The project's own lines merged into the preset as shipped: both are JSON, and its linter joins the preset's.
		{"18-merge", "merge", wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte("{\"version\":\"2\",\"linters\":{\"enable\":[\"errcheck\",\"govet\"]}}\n")}}},
			Project: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte("{\"run\":{\"timeout\":\"5m\"},\"linters\":{\"enable\":[\"gocritic\"]}}\n")}}}}},
		// The rulebook's settings.yml joined with the bindings, and one that says what the bindings decide.
		{"21-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`), Entries: []wire.PresetEntry{
			{Key: "depguard", Target: "source", Severity: wire.SeverityError, Options: json.RawMessage(`{"rules":{"main":{"deny":[{"desc":"no","pkg":"os/exec"}]}}}`), Rules: []string{"go.deps.1"}},
			{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			{Key: "gocritic", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.2"}}}}},
		{"22-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: settingsOfText(`{"linters":{"enable":["govet"]}}`), Entries: []wire.PresetEntry{}}},
		// Two depguard entries that a project's values filled, each with a list of its own, where settings.yml holds no
		// depguard block.
		{"25-preset", "preset", wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Inputs: noSettings(), Entries: filledLists()}},
		// The same two entries merged: the preset as 25-preset answers it, and a list of the project's own.
		{"26-merge", "merge", wire.MergeRequest{ToolVersion: "2.15.0", Entries: filledLists(),
			Preset:  []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(`{"version":"2","linters":{"enable":["depguard"],"settings":{"depguard":{"rules":{"one":{"deny":[{"desc":"d","pkg":"x"}]},"two":{"deny":[{"desc":"d","pkg":"y"}]}}}}},"severity":{"default":"error"},"issues":{"max-issues-per-linter":0,"max-same-issues":0,"uniq-by-line":false},"run":{"relative-path-mode":"wd"}}` + "\n")}}},
			Project: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(`{"linters":{"settings":{"depguard":{"rules":{"own":{"deny":[{"desc":"d","pkg":"z"}]}}}}}}` + "\n")}}}}},
		{"13-rank", "rank", wire.RankRequest{ToolVersion: "2.15.0", Pairs: []wire.Pair{
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`true`), Found: json.RawMessage(`false`)},
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`false`), Found: json.RawMessage(`true`)},
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`true`), Found: json.RawMessage(`true`)}}}},
	}
}

func filledLists() []wire.PresetEntry {
	return []wire.PresetEntry{
		bound("go.deps.1", `{"rules":{"one":{"deny":[{"desc":"d","pkg":"x"}]}}}`),
		bound("go.deps.2", `{"rules":{"two":{"deny":[{"desc":"d","pkg":"y"}]}}}`),
	}
}

func envelope(t *testing.T, k kase) []byte {
	t.Helper()
	body, err := json.Marshal(k.body)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(wire.Request{Contract: 3, Features: []string{}, Op: k.op, Body: body}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

// TestCases serves each request of testdata/cases and holds the plugin's answer to the response beside it.
func TestCases(t *testing.T) {
	for _, k := range cases() {
		t.Run(k.name, func(t *testing.T) {
			p := newTest(t)
			req := envelope(t, k)
			var out bytes.Buffer
			if code := plugin.ServeIO(bytes.NewReader(req), &out, p); code != 0 {
				t.Fatalf("ServeIO %d", code)
			}
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSpace(out.Bytes()), "", "  "); err != nil {
				t.Fatal(err)
			}
			pretty.WriteByte('\n')
			dir := filepath.Join(bundle, "testdata", "cases", k.name)
			if *update {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
				want, err := os.ReadFile(filepath.Join(dir, f))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(want, b) {
					t.Errorf("%s/%s differs:\n%s\nwant\n%s", k.name, f, b, want)
				}
			}
		})
	}
}

// Every recorded case is replayed here as `gragas plugin test` replays it: TestCases builds only some of them, and a
// change of an answer in another one is otherwise seen first by the hosted run.
func TestRecordedCases(t *testing.T) {
	dirs, err := os.ReadDir(filepath.Join(bundle, "testdata", "cases"))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		t.Run(d.Name(), func(t *testing.T) {
			dir := filepath.Join(bundle, "testdata", "cases", d.Name())
			req, err := os.ReadFile(filepath.Join(dir, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if code := plugin.ServeIO(bytes.NewReader(req), &out, newTest(t)); code != 0 {
				t.Fatalf("ServeIO %d", code)
			}
			answer := filepath.Join(dir, "response.json")
			saved, err := os.ReadFile(answer)
			// A case that cases() does not build holds its request alone at first: -update writes its answer once, and
			// never over one that is there.
			if errors.Is(err, fs.ErrNotExist) && *update {
				var pretty bytes.Buffer
				if err := json.Indent(&pretty, bytes.TrimSpace(out.Bytes()), "", "  "); err != nil {
					t.Fatal(err)
				}
				pretty.WriteByte('\n')
				if err := os.WriteFile(answer, pretty.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got, want := canonical(t, out.Bytes()), canonical(t, saved); got != want {
				g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
				i := 0
				for i < len(g)-1 && i < len(w)-1 && g[i] == w[i] {
					i++
				}
				t.Errorf("the answer differs at line %d:\n%s\nwant\n%s", i+1,
					strings.Join(g[max(i-6, 0):min(i+12, len(g))], "\n"), strings.Join(w[max(i-6, 0):min(i+12, len(w))], "\n"))
			}
		})
	}
}

func canonical(t *testing.T, doc []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
