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

const bundle = "5.0.1"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

const workflow = ".github/workflows/a.yml"

const row = `[{"ident":"artipacked","desc":"d","url":"https://example.test/a","ignored":false,"locations":[{"symbolic":{"kind":"Primary","key":{"Local":{"given_path":"/scratch/.github/workflows/a.yml"}}},"concrete":{"location":{"start_point":{"row":4,"column":2}}}}]}]`

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "1.32.0", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
}

func cases() []kase {
	pl := func(for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Round: 0, Fixtures: fixtures}
	}
	cfg := conf("rules:\n  artipacked:\n    ignore: [a.yml:3]\n")
	en := func(have wire.Result) wire.EntriesRequest {
		return wire.EntriesRequest{Gathered: gathered(cfg, have), Target: "source"}
	}
	fd := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, have), Fixtures: []string{workflow}}
	}
	entry := func(key, options string) wire.PresetEntry {
		return wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Options: wire.Value(options), Rules: []string{"zizmor." + key}}
	}
	off := entry("template-injection", "")
	off.Severity, off.Off = "", true
	bd := func(own []wire.File, entries ...wire.PresetEntry) wire.BuildRequest {
		return buildOf(own, entries...)
	}
	cmpOwn := func(text string) wire.CompareRequest {
		return compareOf(text, entry("template-injection", ""), entry("excessive-permissions", ""), entry(unpinned, ""))
	}
	sent := func(path, text string) []wire.File {
		return []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForRun, gathered(nil), workflow)},
		{"3-plan", "plan", pl(wire.ForConfig, gathered(conf("other: 1\n")))},
		{"4-plan", "plan", pl(wire.ForRun, gathered(nil), "../outside")},
		{"21-entries", "entries", en(ran(0, "[]")[0])},
		{"22-entries", "entries", en(ran(1, "")[0])},
		{"23-entries", "entries", wire.EntriesRequest{Gathered: gathered(conf("rules:\n  unpinned-uses:\n    config:\n      policies: {\"*\": any}\n  forbidden-uses:\n    config:\n      deny: [actions/*]\n"), ran(0, "[]")[0]), Target: "source"}},
		{"24-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, ran(0, "[]")[0]), Target: "source"}},
		{"25-findings", "findings", fd(ran(0, "[]")[0])},
		{"26-findings", "findings", fd(ran(13, row)[0])},
		{"27-findings", "findings", fd(ran(1, "")[0])},
		{"31-build", "build", bd(nil, entry(unpinned, `{"any-ref":["o/r/setup"]}`))},
		{"32-build", "build", bd(nil, entry(unpinned, `{"any-ref":["o/r"]}`))},
		{"33-build", "build", bd(sent("project.yml", "rules:\n  template-injection:\n    disable: true\n"), entry("template-injection", ""), entry(unpinned, ""))},
		{"34-build", "build", bd(nil, off)},
		{"41-compare", "compare", cmpOwn("")},
		{"42-compare", "compare", cmpOwn("rules:\n  template-injection:\n    disable: true\n  excessive-permissions:\n    ignore: [ci.yml]\n  unpinned-uses:\n    config:\n      policies: {\"actions/*\": ref-pin}\n")},
		{"43-compare", "compare", cmpOwn("other: 1\n")},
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

// TestManifestCode: nothing in a zizmor 1.32.0 config names a program or a file it runs, so the manifest says so.
func TestManifestCode(t *testing.T) {
	m := manifest(t)
	if got := m["code_configs"]; !reflect.DeepEqual(got, []any{}) {
		t.Errorf("plugin.json code_configs is %v, want []", got)
	}
	if got := m["config_loads_code"]; got != false {
		t.Errorf("plugin.json config_loads_code is %v, want false", got)
	}
}
