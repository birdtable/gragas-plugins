package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "5.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

const workflow = ".github/workflows/a.yml"

const row = ".github/workflows/a.yml:5:3: m [expression]\n"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "1.7.12", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
}

func cases() []kase {
	pl := func(for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Round: 0, Fixtures: fixtures}
	}
	cfg := conf("paths:\n  '**':\n    ignore: [unknown]\n")
	en := func(have wire.Result) wire.EntriesRequest {
		return wire.EntriesRequest{Gathered: gathered(cfg, have), Target: "source"}
	}
	fd := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, have), Fixtures: []string{workflow}}
	}
	byBase := []wire.Config{{Path: "actionlint.yaml", Data: cfg[0].Data}}
	entry := func(key string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: rules}, Files: []string{}, Exempt: []string{}}
	}
	packages := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry("syntax-check", "supply.workflows.2")}}}
	own := func(text string) []wire.File {
		return []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(text)}}}
	}
	build := func(text string) wire.BuildRequest {
		sent := []wire.File{}
		if text != "" {
			sent = own(text)
		}
		return wire.BuildRequest{ToolVersion: "1.7.12", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: packages, Own: sent, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
	}
	warned := build("")
	warned.Level = []wire.RuleLevel{{Rule: "supply.workflows.2", Level: wire.SetWarn, Folders: []string{}}}
	reported := build("")
	reported.Level = []wire.RuleLevel{{Rule: "supply.workflows.2", Level: wire.SetReport, Folders: []string{}}}
	compare := func(text string) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "1.7.12", Packages: packages, Built: []wire.File{}, Own: own(text), Results: []wire.Result{}}
	}
	// A label that matches any name would silence runner-label; a pattern of the project's own stays.
	runner := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{entry("runner-label", "supply.workflows.2"), entry("syntax-check", "supply.workflows.2")}}}
	const anyLabel = "self-hosted-runner:\n  labels: ['*', 'linux-go*']\n"
	labelled := build(anyLabel)
	labelled.Packages = runner
	labelCompare := compare(anyLabel)
	labelCompare.Packages = runner
	const kept = "self-hosted-runner:\n  labels: [gpu]\nconfig-variables: [REGION]\n"
	const ignoring = kept + "paths:\n  '**':\n    ignore: [unexpected]\n"
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForRun, gathered(nil), workflow)},
		{"3-plan", "plan", pl(wire.ForConfig, gathered(conf("other: 1\n")))},
		{"4-plan", "plan", pl(wire.ForRun, gathered(nil), "../outside")},
		{"5-plan", "plan", pl(wire.ForConfig, gathered(byBase))},
		{"21-entries", "entries", en(ran(0, "")[0])},
		{"22-entries", "entries", en(ran(3, "")[0])},
		{"23-entries", "entries", wire.EntriesRequest{Gathered: gathered(byBase, ran(0, "")[0]), Target: "source"}},
		{"24-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, ran(0, "")[0]), Target: "source"}},
		{"25-findings", "findings", fd(ran(0, "")[0])},
		{"26-findings", "findings", fd(ran(1, row)[0])},
		{"27-findings", "findings", fd(ran(3, "")[0])},
		{"31-build", "build", build(ignoring)},
		{"32-build", "build", build("other: 1\n")},
		{"33-build", "build", build("")},
		{"34-build", "build", warned},
		{"35-build", "build", reported},
		{"36-build", "build", labelled},
		{"41-compare", "compare", compare(kept)},
		{"42-compare", "compare", compare(ignoring)},
		{"43-compare", "compare", compare("other: 1\n")},
		{"44-compare", "compare", labelCompare},
	}
}

type kase struct {
	name, op string
	body     any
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

// TestCases holds the committed cases to the requests this file makes and the plugin's answers to them; -update
// writes them.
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
			if *update {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
				if *update {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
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

// TestBothPlansAreAccepted: the plan of a run and of a config is answered, not refused for a word of its argv.
func TestBothPlansAreAccepted(t *testing.T) {
	for _, k := range cases()[:2] {
		var resp map[string]json.RawMessage
		if err := json.Unmarshal(answer(t, envelope(t, k)), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["ok"] == nil {
			t.Errorf("%s: %s", k.name, resp["error"])
		}
	}
}

func manifest(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestManifestNamesTheProjectsOwnConfig: gragas tells a project that keeps a config actionlint takes by itself to move
// its lines, by the manifest's setting, config and the build's own file.
func TestManifestNamesTheProjectsOwnConfig(t *testing.T) {
	m := manifest(t)
	for member, want := range map[string]string{
		"setting": `{"argv":["-config-file","{file}"],"file":"actionlint.yaml"}`,
		"config":  `{"files":[".github/actionlint.yaml",".github/actionlint.yml"]}`,
		"build":   `{"inputs":[],"mark":false,"names":["actionlint.yaml"],"own":"project.yml","readback":{"defaults":["action","credentials","deprecated-commands","env-var","events","expression","glob","id","if-cond","job-needs","matrix","permissions","runner-label","shell-name","syntax-check","workflow-call"]}}`,
	} {
		got, err := json.Marshal(m[member])
		if err != nil || string(got) != want {
			t.Errorf("plugin.json %s is %s, want %s (%v)", member, got, want, err)
		}
	}
}

// TestManifestDigest holds plugin.json's wasm to the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "sha256:" + hex.EncodeToString(sum[:])
	if got := manifest(t)["wasm"]; got != want {
		t.Fatalf("plugin.json carries %v, not %q: rebuild plugin.wasm and write its digest", got, want)
	}
}

// TestRangeIsTheManifests holds the guard's range to the manifest's tool_versions and its program grant.
func TestRangeIsTheManifests(t *testing.T) {
	m := manifest(t)
	progs, _ := m["programs"].([]any)
	if len(progs) != 1 {
		t.Fatalf("want one program grant, got %v", progs)
	}
	g, _ := progs[0].(map[string]any)
	if !reflect.DeepEqual([]any{m["tool_versions"], g["versions"]}, []any{toolVersions, toolVersions}) {
		t.Fatalf("plugin.json carries %v and %v, want %q", m["tool_versions"], g["versions"], toolVersions)
	}
}
