package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

type kase struct {
	name, op string
	body     any
}

func gathered(have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "1.27.5", Scratch: "/scratch", Config: []wire.Config{}, Have: append([]wire.Result{}, have...)}
}

// config is what is gathered for a config of these texts, each as the placed file.
func config(texts ...string) wire.Gathered {
	g := gathered()
	g.Config = configs(texts...)
	return g
}

func cases() []kase {
	placedFile := file(placedAt, `{"on": ["vetlint"], "flags": {"vetlint.allow": "a,b"}}`)
	tools := read(file("tools/go.mod", mod), file("tools/go.sum", "example.test/analyzers v1.2.3 h1:abc=\n"), placedFile)
	built := ran(0, "/cache/vetlint\n", "")
	fx := []string{"a/a.go", "a/clean.go"}
	both := `{"Dir": "/scratch/a", "GoFiles": ["a.go", "clean.go"]}`
	// ran2 is the two runs a findings call reads: go list's answer at round 1 and go vet's at round 2.
	ran2 := func(list string, vet wire.Result) wire.Gathered {
		l := ran(0, list, "")
		l.Round, vet.Round = 1, 2
		return gathered(l, vet)
	}
	pl := func(round int, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: wire.ForRun, Target: "source", Round: round, Fixtures: fixtures}
	}
	return []kase{
		{"1-plan", "plan", pl(0, gathered(), fx...)},
		{"2-plan", "plan", pl(1, gathered(tools), fx...)},
		{"3-plan", "plan", pl(2, gathered(tools, built), fx...)},
		{"4-plan", "plan", pl(1, gathered(read(file("tools/go.mod", "module x\n"), placedFile)), fx...)},
		{"5-plan", "plan", pl(1, gathered(read(file("tools/go.mod", "tool a/x\ntool a/y\n"), placedFile)), fx...)},
		{"6-plan", "plan", pl(1, gathered(), fx...)},
		{"7-plan", "plan", pl(2, gathered(tools, ran(1, "", "go: no such tool\n")), fx...)},
		{"8-plan", "plan", pl(0, gathered())},
		{"9-plan", "plan", wire.PlanRequest{Gathered: gathered(), For: wire.ForConfig, Target: "source"}},
		{"14-plan", "plan", wire.PlanRequest{Gathered: config(`{"on": ["vetlint"], "flags": {}}`), For: wire.ForConfig, Target: "source"}},
		{"28-plan-two-configs", "plan", wire.PlanRequest{Gathered: config("{}", "{}"), For: wire.ForConfig, Target: "source"}},
		{"32-plan", "plan", wire.PlanRequest{Gathered: config(`{"on": ["vetlint"], "flags": {}, "extends": "x"}`), For: wire.ForConfig, Target: "source"}},
		{"29-entries", "entries", wire.EntriesRequest{Gathered: config(`{"build": "example.test/analyzers/cmd/vetlint", "on": ["vetlint", "shown"], "flags": {"vetlint.allow": "a,b"}}`), Target: "source"}},
		// A read nobody asked for, with no file: the answer is 29-entries', and gragas's check of the read-back takes it
		// for the recorded run.
		{"33-entries", "entries", wire.EntriesRequest{Gathered: unasked(config(`{"build": "example.test/analyzers/cmd/vetlint", "on": ["vetlint", "shown"], "flags": {"vetlint.allow": "a,b"}}`)), Target: "source"}},
		{"30-entries-no-file", "entries", wire.EntriesRequest{Gathered: config(), Target: "source"}},
		{"31-entries-not-read", "entries", wire.EntriesRequest{Gathered: config("{}\n"), Target: "source"}},
		{"10-plan", "plan", wire.PlanRequest{Gathered: gathered(), For: wire.ForRun, Target: "config", Fixtures: fx}},
		{"11-findings", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", report)), Fixtures: fx}},
		{"12-findings", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", clean)), Fixtures: fx}},
		{"23-findings-stdout", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, strings.TrimPrefix(report, "# example.test/p\n"), "# example.test/p\n")), Fixtures: fx}},
		{"24-findings-no-report", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: fx}},
		{"13-findings", "findings", wire.FindingsRequest{Gathered: gathered(ran(1, "", "vet: cannot load\n")), Fixtures: fx}},
		{"15-findings", "findings", wire.FindingsRequest{Gathered: gathered(ran(1, "", "")), Fixtures: fx}},
		{"16-findings", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "# example.test/p\n{\"example.test/p\": {\"vetlint\": {\"error\": \"boom\"}}}\n")), Fixtures: fx}},
		{"18-findings-build-line", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: []string{"a/a.go", "a/tagged.go"}}},
		{"19-findings-goos-name", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: []string{"a/a.go", "a/a_windows.go"}}},
		{"20-findings-underscore-name", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: []string{"a/a.go", "a/_a.go"}}},
		{"21-findings-testdata", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: []string{"a/a.go", "a/testdata/a.go"}}},
		{"22-findings-nested-module", "findings", wire.FindingsRequest{Gathered: ran2(both, ran(0, "", "")), Fixtures: []string{"a/a.go", "nested/a.go"}}},
		{"25-build-list", "build", buildOf(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entry("vetlint", `{"flags": {"allow": ["a", "b"]}}`, "go.style.1"))}})},
		// The file holds a flag as one string, so this one reads back as given and a list does not.
		{"34-build", "build", buildOf(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entry("vetlint", `{"flags": {"allow": "a,b"}}`, "go.style.1"))}})},
		{"36-build", "build", buildOf(wire.BuildRequest{Packages: []wire.BuildPackage{
			pack("", entry("vetlint", `{"build": "example.test/analyzers/cmd/vetlint"}`, "go.style.1")),
			pack("svc", entry("shown", "", "go.style.2")),
		}})},
		{"37-build", "build", buildOf(wire.BuildRequest{Packages: []wire.BuildPackage{
			pack("", entry("vetlint", `{"flags": {"allow": "a,b"}}`, "go.style.1")),
			pack("svc", entry("vetlint", "", "go.style.1")),
		}})},
		{"35-build", "build", buildOf(wire.BuildRequest{Packages: []wire.BuildPackage{pack("", entry("vetlint", `{"flags": {"allow": ""}}`, "go.style.1"))}})},
		{"26-build-not-done", "build", buildOf(wire.BuildRequest{
			Packages: []wire.BuildPackage{pack("", entry("vetlint", "", "go.style.1"), entry("shown", "", "go.style.2"))},
			Level:    []wire.RuleLevel{{Rule: "go.style.1", Level: wire.SetWarn}, {Rule: "go.style.2", Level: wire.SetReport}},
		})},
		{"27-plan-no-placed-file", "plan", pl(1, gathered(read(file("tools/go.mod", mod))), fx...)},
		{"17-plan", "plan", pl(1, gathered(read(file("tools/go.mod", mod), file("tools/go.sum", "not a sum line\n"))), fx...)},
	}
}

// unasked is g with one read result that no plan asked for, which holds no file.
func unasked(g wire.Gathered) wire.Gathered {
	g.Have = []wire.Result{{Kind: wire.KindRead, Files: []wire.File{}}}
	return g
}

// buildOf is a build request with every list it does not set empty, as gragas sends it.
func buildOf(r wire.BuildRequest) wire.BuildRequest {
	r.ToolVersion, r.VersionFrom, r.Inputs, r.Places = "1.27.5", "manifest", []wire.File{}, map[string]wire.Value{}
	r.Own, r.LeftOut, r.Changed, r.Shown = []wire.File{}, append([]wire.RuleLeftOut{}, r.LeftOut...), []wire.RuleChange{}, []wire.RuleChange{}
	r.Level = append([]wire.RuleLevel{}, r.Level...)
	for i := range r.Level {
		r.Level[i].Folders = []string{}
	}
	for i := range r.Packages {
		r.Packages[i].Tags = []string{}
		for j := range r.Packages[i].Entries {
			e := &r.Packages[i].Entries[j]
			e.Files, e.Exempt = []string{}, []string{}
		}
	}
	return r
}

func envelope(t *testing.T, k kase) []byte {
	t.Helper()
	body, err := json.Marshal(k.body)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(wire.Request{Contract: 4, Features: []string{}, Op: k.op, Body: body}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := plugin.ServeIO(bytes.NewReader(request), &out, p); code != 0 {
		t.Fatalf("ServeIO %d", code)
	}
	return out.Bytes()
}

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it; -update writes
// them. TestRecordedCases replays every case of the folder.
func TestCases(t *testing.T) {
	for _, k := range cases() {
		t.Run(k.name, func(t *testing.T) {
			req := envelope(t, k)
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSpace(answer(t, req)), "", "  "); err != nil {
				t.Fatal(err)
			}
			pretty.WriteByte('\n')
			dir := filepath.Join(bundle, "testdata", "cases", k.name)
			files := map[string][]byte{"request.json": req, "response.json": pretty.Bytes()}
			if *update {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				for f, b := range files {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			for f, b := range files {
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

func decode(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	return v
}

// TestRecordedCases replays every case in testdata/cases: the answer is the committed one, a second run gives the same
// bytes, and a field the contract does not know changes nothing.
func TestRecordedCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req, err := os.ReadFile(filepath.Join(d, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(d, "response.json"))
			if err != nil {
				t.Fatal(err)
			}
			got := answer(t, req)
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes")
			}
			var env map[string]any
			if err := json.Unmarshal(req, &env); err != nil {
				t.Fatal(err)
			}
			env["unknown_extra"] = true
			if body, ok := env["body"].(map[string]any); ok {
				body["unknown_extra"] = true
			}
			extra, _ := json.Marshal(env)
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}
