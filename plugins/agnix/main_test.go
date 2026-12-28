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

var update = flag.Bool("update", false, "write the responses of the cases; a person reads the diff")

const bundle = "5.0.0"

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
				return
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
// says no config loads code: the plugin takes no key that runs any, so it names no code config.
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
	if m.ConfigLoadsCode {
		t.Error("plugin.json does not declare config_loads_code: false")
	}
	if string(m.CodeConfigs) != "[]" {
		t.Errorf("plugin.json code_configs is %q, want []", m.CodeConfigs)
	}
}

// rulesDigest is rules.txt as taken from agnix 0.62.0. A new tool release is a new list and a new digest.
const rulesDigest = "d670b1fe72da02ece16ca61058371f6870cbec09837ddfb08ac18fe755f5eefc"

// TestRules: rules.txt is the list taken from the release.
func TestRules(t *testing.T) {
	sum := sha256.Sum256([]byte(rulesText))
	if got := hex.EncodeToString(sum[:]); got != rulesDigest {
		t.Errorf("rules.txt has digest %s, not %s", got, rulesDigest)
	}
}

// TestWholeFolderRules: agnix runs these rules only when it walks a folder, and the plugin's run names files. They
// read off, and a build asked to turn one on is refused.
func TestWholeFolderRules(t *testing.T) {
	ids := []string{"AGM-008", "AGM-009", "AS-025", "VER-001", "XP-004", "XP-005", "XP-006"}
	var res struct {
		Ok struct {
			Entries []struct {
				Key string `json:"key"`
				On  bool   `json:"on"`
			} `json:"entries"`
		} `json:"ok"`
	}
	got := answer(t, read(t, bundle, "testdata", "cases", "1-entries", "request.json"))
	if err := json.Unmarshal(got, &res); err != nil {
		t.Fatal(err)
	}
	on := map[string]bool{}
	for _, e := range res.Ok.Entries {
		on[e.Key] = e.On
	}
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if was, known := on[id]; !known || was {
			t.Errorf("%s: listed %t, on %t; want listed and off", id, known, was)
		}
		if _, err := p.Build(buildOf("", entryOf(id, wire.SeverityError))); err == nil {
			t.Errorf("%s: the build turns on a rule the run cannot report", id)
		}
	}
}

// TestPairFolder: the package.json agnix reads for a CLAUDE.md is not named to it and is no file it has to check,
// and any other is named.
func TestPairFolder(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"a/CLAUDE.md", "a/package.json"}
	plan, err := p.Plan(wire.PlanRequest{ToolVersion: "0.62.0", Target: "prose", For: wire.ForRun, Fixtures: files})
	if err != nil {
		t.Fatal(err)
	}
	argv := plan.Steps[0].Run.Argv
	if !slices.Contains(argv, "a/CLAUDE.md") || slices.Contains(argv, "a/package.json") {
		t.Errorf("argv %q: want CLAUDE.md named and package.json not", argv)
	}
	for fixtures, unnamed := range map[[2]string]bool{
		{".claude/CLAUDE.md", "package.json"}:         true,
		{"a/CLAUDE.local.md", "a/package.json"}:       true,
		{".claude/CLAUDE.md", ".claude/package.json"}: false,
		{"a/CLAUDE.md", "b/package.json"}:             false,
		{"a/AGENTS.md", "a/package.json"}:             false,
	} {
		got := named(fixtures[:])
		if slices.Contains(got, fixtures[1]) == unnamed {
			t.Errorf("fixtures %q name %q to agnix", fixtures, got)
		}
	}
	exit := 0
	for checked, ran := range map[string]bool{"0": false, "1": true, "2": false} {
		out := wire.Bytes{Data: []byte(`{"files_checked":` + checked + `,"diagnostics":[]}`)}
		res, err := p.Findings(wire.FindingsRequest{ToolVersion: "0.62.0", Fixtures: files, Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &out}}})
		if err != nil {
			t.Fatal(err)
		}
		if res.Ran != ran {
			t.Errorf("%s files checked: ran %t, want %t (%s)", checked, res.Ran, ran, res.Why)
		}
	}
}

func entryOf(id string, severity wire.Severity, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: id, Target: "prose", Severity: severity, Rules: rules}, Files: []string{}, Exempt: []string{}}
}

func buildOf(own string, entries ...wire.BuildEntry) wire.BuildRequest {
	files := []wire.File{}
	if own != "" {
		files = []wire.File{{Path: "project.toml", Data: wire.Bytes{Data: []byte(own)}}}
	}
	return wire.BuildRequest{ToolVersion: "0.62.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: entries}}, Own: files, LeftOut: []wire.RuleLeftOut{},
		Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
}

// The engine reports a config of the project's own where the manifest names the built file and the tool's usual names.
func TestManifestNamesTheProjectsOwnConfig(t *testing.T) {
	var m struct {
		Setting struct{ Argv []string }  `json:"setting"`
		Config  struct{ Files []string } `json:"config"`
		Build   struct{ Own string }     `json:"build"`
	}
	if err := json.Unmarshal(read(t, bundle, "plugin.json"), &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Config.Files, []string{".agnix.toml"}) || m.Build.Own != "project.toml" || !slices.Contains(m.Setting.Argv, "--config") {
		t.Fatalf("config.files %q, build.own %q, setting.argv %q", m.Config.Files, m.Build.Own, m.Setting.Argv)
	}
}

// One config has one level a rule: across folders the strictest is built, and in one folder two that differ are refused.
func TestTwoEntriesOfOneRule(t *testing.T) {
	one, other := entryOf("AS-001", wire.SeverityError), entryOf("AS-001", wire.SeverityWarning)
	if _, err := (Agnix{}).Build(buildOf("", one, other)); err == nil {
		t.Error("two levels in one folder are built")
	}
	req := buildOf("", one)
	req.Packages = append(req.Packages, wire.BuildPackage{Folder: "sub", Tags: []string{}, Entries: []wire.BuildEntry{other}})
	got, err := Agnix{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Files[0].Text, `"AS-001" = "Error"`) {
		t.Error("the strictest level of the folders is not built")
	}
}

func TestAWarnedRuleBesideOneThatKeepsItsKeyAnErrorIsNotDone(t *testing.T) {
	req := buildOf("", entryOf("AS-001", wire.SeverityError))
	req.Packages[0].Entries[0].Rules = []string{"one", "other"}
	req.Level = []wire.RuleLevel{{Rule: "other", Level: wire.SetWarn}}
	got, err := Agnix{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Files[0].Text, `"AS-001" = "Error"`) {
		t.Error("the key is not kept an error")
	}
	want := []wire.NotDone{{Rule: "other", What: "level", Folders: []string{""}, Why: "AS-001 has one level, and another rule keeps it an error"}}
	if !reflect.DeepEqual(got.NotDone, want) {
		t.Errorf("not_done = %+v, want %+v", got.NotDone, want)
	}
	// An entry that is a warning already is what the project asked for.
	req.Packages[0].Entries[0].Severity = wire.SeverityWarning
	if got, err = (Agnix{}).Build(req); err != nil || len(got.NotDone) != 0 {
		t.Errorf("a warning entry: %+v %v", got.NotDone, err)
	}
}
