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

const bundle = "3.0.0"

// The record job runs these tests with -update. The cases here are written by hand, so it writes nothing.
var _ = flag.Bool("update", false, "accepted for the record job; no case is written")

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

func read(t *testing.T, path ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestCases replays each testdata case: the response is the one committed, and a second run gives the same bytes.
func TestCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req := read(t, d, "request.json")
			want := read(t, d, "response.json")
			got := answer(t, req)
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes\n first: %s\nsecond: %s", got, again)
			}
		})
	}
}

// TestManifest: the manifest's digest is that of the plugin.wasm beside it, its version range is the plugin's, and it
// says a config can load code, as a lychee config's preprocess command does.
func TestManifest(t *testing.T) {
	var m struct {
		Wasm            string `json:"wasm"`
		ToolVersions    string `json:"tool_versions"`
		ConfigLoadsCode bool   `json:"config_loads_code"`
	}
	if err := json.Unmarshal(read(t, bundle, "manifest.json"), &m); err != nil {
		t.Fatalf("manifest.json is not JSON: %v", err)
	}
	sum := sha256.Sum256(read(t, bundle, "plugin.wasm"))
	if want := "sha256:" + hex.EncodeToString(sum[:]); m.Wasm != want {
		t.Errorf("manifest.json carries %s, not %s: rebuild plugin.wasm and write its digest", m.Wasm, want)
	}
	if m.ToolVersions != toolVersions {
		t.Errorf("manifest.json serves %q, the plugin %q", m.ToolVersions, toolVersions)
	}
	if !m.ConfigLoadsCode {
		t.Error("manifest.json does not declare config_loads_code: true")
	}
}

// TestLeftOutFixture: lychee passes over a named file that exclude_path matches and exits 0, so such a run did not
// run, with or without the warning it prints.
func TestLeftOutFixture(t *testing.T) {
	base := string(read(t, bundle, "testdata", "cases", "14-findings", "request.json"))
	config := func(toml string) string {
		b, err := json.Marshal([]map[string]any{{"path": "lychee.toml", "data": map[string]string{"text": toml}}})
		if err != nil {
			t.Fatal(err)
		}
		return strings.Replace(base, `"config": []`, `"config": `+string(b), 1)
	}
	warned := strings.Replace(base, `"stderr": {
          "text": ""`, `"stderr": {
          "text": "[WARN] docs/clean.md: No files found for this input source\n"`, 1)
	for name, c := range map[string]struct {
		req string
		ran bool
	}{
		"a pattern that matches a fixture": {config("exclude_path = ['^docs/']\n"), false},
		"a pattern that matches none":      {config("exclude_path = ['vendor']\n"), true},
		"lychee's own warning":             {warned, false},
	} {
		var res struct {
			Ok *struct {
				Ran bool `json:"ran"`
			} `json:"ok"`
		}
		got := answer(t, []byte(c.req))
		if err := json.Unmarshal(got, &res); err != nil || res.Ok == nil {
			t.Fatalf("%s: no findings response (%v): %s", name, err, got)
		}
		if res.Ok.Ran != c.ran {
			t.Errorf("%s: ran %t, want %t: %s", name, res.Ok.Ran, c.ran, got)
		}
	}
	// A pattern the plugin cannot read is one it cannot answer for.
	if got := answer(t, []byte(config("exclude_path = ['(?=a)']\n"))); !strings.Contains(string(got), "exclude_path") {
		t.Errorf("a pattern that does not compile passes: %s", got)
	}
}
