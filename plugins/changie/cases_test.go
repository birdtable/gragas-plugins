package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

func cases() []kase {
	build := func(value string) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "1.26.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: packages(value), Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
	}
	compare := func(text string) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "1.26.0", Packages: packages(unreleased), Built: []wire.File{}, Own: own(text), Results: []wire.Result{}}
	}
	config := func(name, text string) []wire.Config {
		return []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}}
	}
	plan := func(text string) wire.PlanRequest {
		return wire.PlanRequest{ToolVersion: "1.26.0", Config: config(".changie.yaml", text), Have: []wire.Result{}, For: wire.ForConfig, Target: "source", Fixtures: []string{}}
	}
	entries := func(config []wire.Config, have ...wire.Result) wire.EntriesRequest {
		if config == nil {
			config = []wire.Config{}
		}
		return wire.EntriesRequest{ToolVersion: "1.26.0", Config: config, Have: append([]wire.Result{}, have...), Target: "source"}
	}
	return []kase{
		{"1-build", "build", build(unreleased)},
		{"2-build-not-written", "build", build("")},
		{"3-compare", "compare", compare("unreleasedDir: unreleased\n")},
		{"4-compare", "compare", compare("unreleasedDir: next\n")},
		{"5-compare", "compare", compare("kinds: [")},
		{"6-compare", "compare", noConfig(compare(""))},
		{"7-build", "build", build("1")},
		{"8-plan", "plan", plan("unreleasedDir: unreleased\n")},
		{"9-plan", "plan", plan("kinds: [")},
		{"10-entries", "entries", entries(nil, recorded())},
		{"11-entries", "entries", entries(config(builtName, header+"{\"unreleasedDir\":\"unreleased\"}\n"))},
		{"12-entries", "entries", entries(config(".changie.yaml", "kinds: ["))},
	}
}

// recording is the project's config the entries case 10 was read over, as testdata/recordings holds it.
const recording = "testdata/recordings/1.26.0/0-0.files"

func recorded() wire.Result {
	b, err := os.ReadFile(filepath.Join(bundle, recording, ".changie.yaml"))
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

func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	return plugintest.Answer(t, New, request)
}

// TestCases holds the committed cases to the requests this file makes and the plugin's answers to them; -update
// writes them.
func TestCases(t *testing.T) {
	var all []plugintest.Case
	for _, k := range cases() {
		all = append(all, plugintest.Case{Name: k.name, Op: wire.Op(k.op), Body: k.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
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
