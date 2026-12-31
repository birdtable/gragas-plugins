package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

func cases() []kase {
	build := func(values map[string]string) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "2.0.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: packages(values), Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
	}
	compare := func(text string) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "2.0.0", Packages: packages(both), Built: []wire.File{}, Own: own(text), Results: []wire.Result{}}
	}
	config := func(name, text string) []wire.Config {
		return []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}}
	}
	plan := func(text string) wire.PlanRequest {
		return wire.PlanRequest{ToolVersion: "2.0.0", Config: config(".goreleaser.yaml", text), Have: []wire.Result{}, For: wire.ForConfig, Target: "source", Fixtures: []string{}}
	}
	entries := func(config []wire.Config, have ...wire.Result) wire.EntriesRequest {
		if config == nil {
			config = []wire.Config{}
		}
		return wire.EntriesRequest{ToolVersion: "2.0.0", Config: config, Have: append([]wire.Result{}, have...), Target: "source"}
	}
	return []kase{
		{"1-build", "build", build(both)},
		{"2-build-not-written", "build", build(map[string]string{archivesKey: "", changelogKey: "false"})},
		{"3-compare", "compare", compare("archives:\n  - files: [LICENSE, NOTICE]\n")},
		{"4-compare", "compare", compare("archives:\n  - files: [LICENSE]\nchangelog:\n  disable: true\n")},
		{"5-compare", "compare", compare("archives: {")},
		{"6-compare", "compare", compare("archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        formats: [binary]\n")},
		{"7-compare", "compare", noConfig(compare(""))},
		{"8-build", "build", build(map[string]string{changelogKey: "1"})},
		{"9-plan", "plan", plan("archives:\n  - files: [LICENSE, NOTICE]\n")},
		{"10-plan", "plan", plan("archives: {")},
		{"11-entries", "entries", entries(nil, recorded())},
		{"12-entries", "entries", entries(config(builtName, header+fmt.Sprintf("{%q:[\"LICENSE\",\"NOTICE\"],%q:false}\n", archivesKey, changelogKey)))},
		{"13-entries", "entries", entries(config(".goreleaser.yaml", "changelog:\n  disable: '{{ .Env.X }}'\n"))},
	}
}

// recording is the project's config the entries case 11 was read over, as testdata/recordings holds it.
const recording = "testdata/recordings/2.0.0/0-0.files"

func recorded() wire.Result {
	b, err := os.ReadFile(filepath.Join(bundle, recording, ".goreleaser.yaml"))
	if err != nil {
		panic(err)
	}
	return wire.Result{Kind: wire.KindRead, Files: own(string(b))}
}

func noConfig(r wire.CompareRequest) wire.CompareRequest {
	r.Own = []wire.File{}
	return r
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
