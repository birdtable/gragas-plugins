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
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "4.0.0"

var update = flag.Bool("update", false, "write the response of each testdata case; a person reads the diff")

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
			got := answer(t, req)
			if *update {
				var pretty bytes.Buffer
				if err := json.Indent(&pretty, bytes.TrimSpace(got), "", "  "); err != nil {
					t.Fatal(err)
				}
				pretty.WriteByte('\n')
				if err := os.WriteFile(filepath.Join(d, "response.json"), pretty.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := read(t, d, "response.json")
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
	if string(m.CodeConfigs) != "[]" {
		t.Errorf("plugin.json code_configs is %q, want []", m.CodeConfigs)
	}
}

func built(key string, severity wire.Severity, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "prose", Severity: severity, Rules: rules},
		Files: []string{}, Exempt: []string{}}
}

// TestBuildStyles: a rule of another style names StylesPath, and a trial rule is written as a warning. No golden
// holds it, as the read-back of a golden gets the built file and no styles folder beside it.
func TestBuildStyles(t *testing.T) {
	hedge := built("House.Hedge", wire.SeverityError)
	hedge.Trial = true
	off := built("Vale.Spelling", "")
	off.Off = true
	got, err := Vale{}.Build(wire.BuildRequest{Mark: "Made by a test.", Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{
		hedge, built("House.Must", wire.SeverityError), off,
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	const want = "# Made by a test.\nStylesPath = styles\n\n[*.md]\nHouse.Hedge = warning\nHouse.Must = error\nVale.Spelling = NO\n"
	if len(got.Files) != 1 || got.Files[0].Text != want {
		t.Errorf("built %+v, not %q", got.Files, want)
	}
}

// TestOneConfig holds what one config for a run cannot carry out, and that a warned rule is written as one. Risk: a
// project told a folder is left alone, or a rule warns, where Vale fails the run.
func TestOneConfig(t *testing.T) {
	req := wire.BuildRequest{
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{built("House.Must", wire.SeverityError, "kept", "soft"), built("House.Soft", wire.SeverityError, "warned")}},
			{Folder: "docs", Entries: []wire.BuildEntry{}},
		},
		LeftOut: []wire.RuleLeftOut{{Rule: "kept", Folders: []string{"old"}, Until: "2027-01-01"}},
		Level:   []wire.RuleLevel{{Rule: "soft", Level: wire.SetWarn}, {Rule: "warned", Level: wire.SetWarn}},
	}
	got, err := Vale{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"House.Must = error\n", "House.Soft = warning\n"} {
		if !strings.Contains(got.Files[0].Text, w) {
			t.Errorf("built %q, without %q", got.Files[0].Text, w)
		}
	}
	missed := map[string]bool{}
	for _, n := range got.NotDone {
		missed[n.Rule+" "+n.What+" "+strings.Join(n.Folders, ",")] = true
	}
	for _, w := range []string{"soft level-warn ", "kept leave-out-folder old", "kept exempt docs", "warned exempt docs"} {
		if !missed[w] {
			t.Errorf("not_done %v does not hold %q", missed, w)
		}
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
