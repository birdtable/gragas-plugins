package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "3.0.0"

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
// says a config can load code, as a script rule and a Transform both do. It names no code config, as the plugin refuses
// both.
func TestManifest(t *testing.T) {
	var m struct {
		Wasm            string          `json:"wasm"`
		ToolVersions    string          `json:"tool_versions"`
		ConfigLoadsCode bool            `json:"config_loads_code"`
		CodeConfigs     json.RawMessage `json:"code_configs"`
	}
	if err := json.Unmarshal(read(t, bundle, "manifest.json"), &m); err != nil {
		t.Fatalf("manifest.json is not JSON: %v", err)
	}
	sum := sha256.Sum256(read(t, bundle, "plugin.wasm"))
	if want := "sha256:" + hex.EncodeToString(sum[:]); m.Wasm != want {
		t.Errorf("manifest.json carries %s, not %s: rebuild plugin.wasm (see README.md) and write its digest", m.Wasm, want)
	}
	if m.ToolVersions != toolVersions {
		t.Errorf("manifest.json serves %q, the plugin %q", m.ToolVersions, toolVersions)
	}
	if !m.ConfigLoadsCode {
		t.Error("manifest.json does not declare config_loads_code: true")
	}
	if string(m.CodeConfigs) != "[]" {
		t.Errorf("manifest.json code_configs is %q, want []", m.CodeConfigs)
	}
}

// TestPresetStyles: a preset with a rule of another style names StylesPath and writes a trial rule as a warning. No
// golden holds it, as the read-back of a golden gets the preset's file and no styles folder beside it.
func TestPresetStyles(t *testing.T) {
	got, err := Vale{}.Preset(wire.PresetRequest{Mark: "Made by a test.", Entries: []wire.PresetEntry{
		{Key: "House.Hedge", Target: "prose", Severity: wire.SeverityError, Trial: true},
		{Key: "House.Must", Target: "prose", Severity: wire.SeverityError},
		{Key: "Vale.Spelling", Target: "prose", Off: true},
	}})
	if err != nil {
		t.Fatal(err)
	}
	const want = "# Made by a test.\nStylesPath = styles\n\n[*.md]\nHouse.Hedge = warning\nHouse.Must = error\nVale.Spelling = NO\n"
	if len(got.Files) != 1 || got.Files[0].Text != want {
		t.Errorf("preset wrote %+v, not %q", got.Files, want)
	}
}

// TestVocabularyShown: an accepted word drops findings of every rule and a rejected one is what Vale.Avoid reports,
// so both stand in the entries' options.
func TestVocabularyShown(t *testing.T) {
	req := strings.Replace(string(read(t, bundle, "testdata", "cases", "1-entries", "request.json")),
		`"text": "Vale\n"`, `"text": "# a comment\nVale\n\ngragas\n"`, 1)
	var res struct {
		Ok struct {
			Entries []struct {
				Key     string          `json:"key"`
				On      bool            `json:"on"`
				Options json.RawMessage `json:"options"`
			} `json:"entries"`
		} `json:"ok"`
	}
	if err := json.Unmarshal(answer(t, []byte(req)), &res); err != nil || len(res.Ok.Entries) == 0 {
		t.Fatalf("no entries (%v)", err)
	}
	for _, e := range res.Ok.Entries {
		want := ""
		if e.On {
			want = `{"vocabulary":{"accept":["Vale","gragas"]}}`
		}
		var got bytes.Buffer
		if len(e.Options) > 0 {
			if err := json.Compact(&got, e.Options); err != nil {
				t.Fatal(err)
			}
		}
		if got.String() != want {
			t.Errorf("%s: options %q, want %q", e.Key, got.String(), want)
		}
	}
}
