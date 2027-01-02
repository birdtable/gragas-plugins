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
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "4.0.0"

var update = flag.Bool("update", false, "write each case's response.json from the plugin's answer; a person reads the diff")

// answer is what the plugin says to one request: the same ServeIO the wasm module runs on its stdin and stdout.
func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	return plugintest.Answer(t, New, request)
}

// TestCases replays each testdata case: the response is the one committed, a second run gives the same bytes, and a
// field the contract does not know in the request changes nothing.
func TestCases(t *testing.T) {
	plugintest.Replay(t, New, filepath.Join(bundle, "testdata", "cases"), *update)
}

// TestNothingElseChangesAnAnswer: a second run gives the same bytes, and so does a
// request with a field the plugin does not know.
func TestNothingElseChangesAnAnswer(t *testing.T) {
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
			got := answer(t, req)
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
			extra, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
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

// TestServedVersions: the module serves the lowest version a run is recorded of and refuses the one below it.
func TestServedVersions(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for version, served := range map[string]bool{"3.7.3": false, "3.7.4": true, "3.9.10": true, "3.10.0": false} {
		_, err := p.Plan(wire.PlanRequest{ToolVersion: version, Target: "source", For: wire.ForRun, Fixtures: []string{"a.ts"}})
		if (err == nil) != served {
			t.Errorf("%s: served %v, error %v", version, served, err)
		}
	}
}

// TestManifest: the manifest states the versions the plugin takes, and that it runs no config of the project.
func TestManifest(t *testing.T) {
	m := manifest(t)
	// The three say where pnpm puts the tool; gate/installs holds what stands in them.
	if got, _ := m["needs"].([]any); !slices.Equal(got, []any{"installed-at", "installed-link", "version-ends-at"}) {
		t.Errorf("needs %v, want the three features of the installed tool's places", m["needs"])
	}
	if m["tool_versions"] != toolVersions || m["config_loads_code"] != false {
		t.Errorf("tool_versions %v, config_loads_code %v", m["tool_versions"], m["config_loads_code"])
	}
	if got, ok := m["code_configs"].([]any); !ok || len(got) != 0 {
		t.Errorf("code_configs %v, want an empty list", m["code_configs"])
	}
}

// TestManifestAnswers: gragas places the script and one built file with the project's own options in it, and no package file is a
// config to be moved.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	for key, want := range map[string]any{
		"delivery": "place",
		"place":    []any{scriptName, presetName},
		"setting":  map[string]any{"file": presetName, "argv": []any{"--config", "{file}"}},
		"build":    map[string]any{"names": []any{scriptName, presetName, shownName}, "inputs": []any{}, "mark": false, "own": "project.json"},
		"provides": []any{"plan", "entries", "findings", "build", "compare"},
	} {
		if !reflect.DeepEqual(m[key], want) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], want)
		}
	}
	files, _ := m["config"].(map[string]any)["files"].([]any)
	if len(files) == 0 || slices.Contains(files, any("package.json")) || slices.Contains(files, any("package.yaml")) {
		t.Errorf("config.files %v, want the configs and no package file", files)
	}
	line, _ := m["wiring"].(map[string]any)["run_line"].(string)
	if want := "node " + scriptAt + " --config " + presetAt; line != want {
		t.Errorf("run_line %q is not %q", line, want)
	}
}
