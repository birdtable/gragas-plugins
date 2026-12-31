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
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

const bundle = "5.2.0"

var update = flag.Bool("update", false, "write each case's response.json from the plugin's answer; a person reads the diff")

// answer is what the plugin says to one request: the same ServeIO the wasm module runs on its stdin and stdout.
func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	plugin.ServeIO(bytes.NewReader(request), &out, p)
	return out.Bytes()
}

func decode(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	return v
}

// TestCases replays each testdata case: the response is the one committed, a second run gives the same bytes, and a
// field the contract does not know in the request changes nothing.
func TestCases(t *testing.T) {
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
			if *update && !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				if err := os.WriteFile(filepath.Join(d, "response.json"), got, 0o644); err != nil {
					t.Fatal(err)
				}
				want = got
			}
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes\n first: %s\nsecond: %s", got, again)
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

// TestManifestDigest: the manifest's wasm digest is the one of the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "sha256:" + hex.EncodeToString(sum[:])
	if got := manifest(t)["wasm"]; got != want {
		t.Fatalf("plugin.json carries %v, not %q: rebuild plugin.wasm (see README.md) and write its digest", got, want)
	}
}

// TestPresetGolden: the preset answer of case 8, written as gragas prints a preset, is byte for byte the golden taken
// from gragas on release-1 (internal/core/api/testdata/presets/eslint.golden), less the line gragas adds for the install
// hint, which is not the plugin's, and with what this plugin adds at contract 3: the parsers.
func TestPresetGolden(t *testing.T) {
	req, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "8-preset", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
			Notes []string
		}
	}
	if err := json.Unmarshal(answer(t, req), &resp); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, f := range resp.Ok.Files {
		got.WriteString("=== " + f.Path + " (eslint, copy-once false)\n" + f.Text)
	}
	for _, n := range resp.Ok.Notes {
		got.WriteString("note: " + n + "\n")
	}
	want, err := os.ReadFile(filepath.Join(bundle, "testdata", "golden", "preset.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Fatalf("the preset differs from the golden\n got: %q\nwant: %q", got.String(), want)
	}
}

// manifest is the plugin.json of the bundle, read as JSON.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("plugin.json is not JSON: %v", err)
	}
	return m
}

// TestManifestDeclaresConfigLoadsCode: an ESLint config is code (a flat config is a JS module, and a plugin it names
// runs), so the manifest says so and the engine reads every config of the tool sandboxed. A manifest without the
// member, and one that says false, must each fail the check.
func TestManifestDeclaresConfigLoadsCode(t *testing.T) {
	declares := func(m map[string]any) bool { return m["config_loads_code"] == true }
	m := manifest(t)
	if !declares(m) {
		t.Fatalf("plugin.json does not declare config_loads_code: true")
	}
	m["config_loads_code"] = false
	if declares(m) {
		t.Fatalf("the check passes a manifest that declares config_loads_code: false")
	}
	delete(m, "config_loads_code")
	if declares(m) {
		t.Fatalf("the check passes a manifest that does not declare config_loads_code")
	}
}

// TestManifestNeedsOffEntries: ESLint's off word is 0 and its preset writes a rule switched off as an entry with
// no severity (the SDK's off-entries feature), so the manifest needs the feature and an engine without it
// refuses the plugin at open. It needs entry-except too, for the exceptions a read sends, and built-results, without
// which compare is sent no print, and compare-unseen, without which its answer is refused, and pair-trees,
// without which no pair of trees is run, and run-line-shown, which gragas holds with
// wiring.run_line_shown, and entry-checker, without which no entry says where its checker is. A plant with the needs removed must fail the check.
func TestManifestNeedsOffEntries(t *testing.T) {
	needs := func(m map[string]any) bool {
		list, _ := m["needs"].([]any)
		return len(list) == 7 && list[0] == "off-entries" && list[1] == "entry-except" && list[2] == "built-results" && list[3] == "compare-unseen" && list[4] == "pair-trees" && list[5] == "run-line-shown" && list[6] == "entry-checker"
	}
	m := manifest(t)
	if !needs(m) {
		t.Fatalf("plugin.json does not need what it uses: %v", m["needs"])
	}
	m["needs"] = []any{}
	if needs(m) {
		t.Fatalf("the check passes a manifest that needs nothing")
	}
}

// asBuild is the build request of one package at the root that holds the entries of this request.
func asBuild(request []byte) []byte {
	var env struct {
		Body struct {
			Entries     []map[string]any `json:"entries"`
			Mark        string           `json:"mark"`
			ToolVersion string           `json:"tool_version"`
		} `json:"body"`
	}
	if err := json.Unmarshal(request, &env); err != nil {
		panic(err)
	}
	for _, e := range env.Body.Entries {
		e["files"], e["exempt"] = []string{}, []string{}
		if e["trial"] == nil {
			e["trial"] = false
		}
	}
	none := []any{}
	out, err := json.Marshal(map[string]any{"contract": 4, "features": none, "op": "build", "body": map[string]any{
		"tool_version": env.Body.ToolVersion, "version_from": "manifest", "mark": env.Body.Mark, "inputs": none, "places": map[string]any{},
		"packages": []any{map[string]any{"folder": "", "tags": none, "entries": env.Body.Entries}},
		"own":      none, "left_out": none, "level": none, "changed": none, "shown": none}})
	if err != nil {
		panic(err)
	}
	return out
}
