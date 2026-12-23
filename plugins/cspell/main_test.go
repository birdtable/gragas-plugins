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
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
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
// says a config can load code, as a cspell.config.cjs does.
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

// TestSkippedFixture: cspell passes over a file that ignorePaths, files or maxFileSize leaves out and exits 0, so a
// run that skipped one did not run.
func TestSkippedFixture(t *testing.T) {
	req := strings.Replace(string(read(t, bundle, "testdata", "cases", "16-findings", "request.json")),
		`\"skippedFiles\": 0`, `\"skippedFiles\": 1`, 1)
	var res struct {
		Ok struct {
			Ran bool `json:"ran"`
		} `json:"ok"`
	}
	got := answer(t, []byte(req))
	if err := json.Unmarshal(got, &res); err != nil || !strings.Contains(string(got), `"ran"`) {
		t.Fatalf("no findings response (%v): %s", err, got)
	}
	if res.Ok.Ran {
		t.Errorf("a run that skipped a fixture reads as run: %s", got)
	}
}

// TestDictionaryImport: an imported dictionary package can turn dictionaries on, so the entry shows it and the preset
// writes it back.
func TestDictionaryImport(t *testing.T) {
	const name = "@cspell/dict-de-de/cspell-ext.json"
	got := answer(t, read(t, bundle, "testdata", "cases", "14-entries", "request.json"))
	var res struct {
		Ok struct {
			Entries []struct {
				Options struct {
					Import []string `json:"import"`
				} `json:"options"`
			} `json:"entries"`
		} `json:"ok"`
	}
	if err := json.Unmarshal(got, &res); err != nil || len(res.Ok.Entries) != 1 {
		t.Fatalf("no entry (%v): %s", err, got)
	}
	if !slices.Equal(res.Ok.Entries[0].Options.Import, []string{name}) {
		t.Errorf("the entry does not show the import: %s", got)
	}
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	write := func(options string) (wire.PresetResponse, error) {
		return p.Preset(wire.PresetRequest{ToolVersion: "10.4.0", Entries: []wire.PresetEntry{{
			Key: "language", Target: "source", Severity: wire.SeverityError,
			Value: wire.Value(`"en"`), Options: wire.Value(options),
		}}})
	}
	out, err := write(`{"import":["` + name + `"]}`)
	if err != nil || len(out.Files) != 1 || !strings.Contains(out.Files[0].Text, name) {
		t.Errorf("the preset does not write the import (%v): %v", err, out.Files)
	}
	for _, bad := range []string{`["./other.json"]`, `["@cspell/dict-de-de/../../x/cspell-ext.json"]`, `"` + name + `"`, `[1]`} {
		if _, err := write(`{"import":` + bad + `}`); err == nil {
			t.Errorf("the preset writes the import %s", bad)
		}
	}
}
