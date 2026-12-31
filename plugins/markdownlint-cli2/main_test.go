package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
)

const bundle = "4.0.1"

// rulesDigest is rules.txt as taken from markdownlint 0.42.0's lib/rules.mjs. A new tool release is a new list and a
// new digest, never an edit of one rule.
const rulesDigest = "ccbe8a6a64740e23b617cde050a2d9cb3f52c2e75e893fbaaa897b60b67facd6"

// answer is what the plugin says to one request: the same ServeIO the wasm module runs on its stdin and stdout.
func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	return plugintest.Answer(t, New, request)
}

func read(t *testing.T, path ...string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(path...))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var update = flag.Bool("update", false, "write each case's response.json from the plugin's answer; a person reads the diff")

// TestCases replays each testdata case: the response is the one committed, and a second run gives the same bytes.
func TestCases(t *testing.T) {
	plugintest.Replay(t, New, filepath.Join(bundle, "testdata", "cases"), *update)
}

// TestNothingElseChangesAnAnswer: a second run gives the same bytes.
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
		})
	}
}

// TestManifest: the manifest's digest is that of the plugin.wasm beside it, its version range is the plugin's, and it
// says a config can load code, as a .cjs config and a custom rule named by a data config both do.
func TestManifest(t *testing.T) {
	var m struct {
		Wasm            string `json:"wasm"`
		ToolVersions    string `json:"tool_versions"`
		ConfigLoadsCode bool   `json:"config_loads_code"`
	}
	if err := json.Unmarshal(read(t, bundle, "plugin.json"), &m); err != nil {
		t.Fatalf("plugin.json is not JSON: %v", err)
	}
	sum := sha256.Sum256(read(t, bundle, "plugin.wasm"))
	if want := "sha256:" + hex.EncodeToString(sum[:]); m.Wasm != want {
		t.Errorf("plugin.json carries %s, not %s: rebuild plugin.wasm (see README.md) and write its digest", m.Wasm, want)
	}
	if m.ToolVersions != toolVersions {
		t.Errorf("plugin.json serves %q, the plugin %q", m.ToolVersions, toolVersions)
	}
	if !m.ConfigLoadsCode {
		t.Error("plugin.json does not declare config_loads_code: true")
	}
}

// TestRules: rules.txt is the list taken from the library.
func TestRules(t *testing.T) {
	sum := sha256.Sum256([]byte(rulesText))
	if got := hex.EncodeToString(sum[:]); got != rulesDigest {
		t.Errorf("rules.txt has digest %s, not %s", got, rulesDigest)
	}
}
