package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "4.0.0"

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

// planted is the report jscpd 5.4.4 wrote over two equal files, cut to what the plugin reads, with the scratch folder
// as /scratch; clean is the same with no clone.
const (
	planted = `{"duplicates":[{"firstFile":{"end":9,"name":"/scratch/a.ts","start":1},"secondFile":{"end":9,"name":"/scratch/b.ts","start":1}}],"statistics":{}}`
	clean   = `{"duplicates":[],"statistics":{}}`
)

type kase struct {
	name, op string
	body     any
}

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "5.4.4", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func ran(exit int, stderr, report string) wire.Result {
	cut := false
	out := wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte{}}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
	if report != "" {
		out.Files = []wire.File{file(reportFile, report)}
	}
	return out
}

func buildEntry(options, rule string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: entry, Target: "source", Severity: wire.SeverityError, Options: wire.Value(options), Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
}

const usual = `{"minLines":5,"minTokens":50}`

func packages(folders map[string]string) []wire.BuildPackage {
	out := []wire.BuildPackage{}
	for _, folder := range []string{"", "packages/a"} {
		if options, ok := folders[folder]; ok {
			out = append(out, wire.BuildPackage{Folder: folder, Tags: []string{}, Entries: []wire.BuildEntry{buildEntry(options, "code.copy.1")}})
		}
	}
	return out
}

func cases() []kase {
	pl := func(for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Fixtures: fixtures}
	}
	en := func(config ...wire.Config) wire.EntriesRequest {
		return wire.EntriesRequest{Gathered: gathered(config), Target: "source"}
	}
	fi := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(nil, have), Fixtures: []string{"a.ts", "b.ts"}}
	}
	bu := func(folders map[string]string) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "5.4.4", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: packages(folders), Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/jscpd"}
	}
	root := map[string]string{"": usual}
	left := bu(root)
	left.LeftOut = []wire.RuleLeftOut{{Rule: "code.copy.1", Folders: []string{"packages/b"}}}
	left.Level = []wire.RuleLevel{{Rule: "code.copy.1", Folders: []string{}, Level: wire.SetReport}}
	built := file(".gragas/presets/jscpd/jscpd.json", "{\n  \"minTokens\": 50,\n  \"minLines\": 5\n}\n")
	co := func(built []wire.File, own ...wire.File) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "5.4.4", Packages: packages(root), Built: append([]wire.File{}, built...), Own: append([]wire.File{}, own...), Results: []wire.Result{}}
	}
	// The rule book asks for fewer tokens than jscpd's own 50.
	low := co([]wire.File{file(".gragas/presets/jscpd/jscpd.json", "{\n  \"minTokens\": 30,\n  \"minLines\": 5\n}\n")}, file(".jscpd.json", "{\n  \"minLines\": 5\n}\n"))
	low.Packages = packages(map[string]string{"": `{"minLines":5,"minTokens":30}`})
	return []kase{
		{"plan-config", "plan", pl(wire.ForConfig, gathered(nil))},
		{"plan-run", "plan", pl(wire.ForRun, gathered(nil), "a.ts", "b.ts")},
		{"plan-refused-fixture", "plan", pl(wire.ForRun, gathered(nil), "../a.ts")},
		{"plan-refused-config", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".jscpd.json", `{"ignore":["a"]}`)}))},
		{"entries-default", "entries", en()},
		{"entries-config", "entries", en(conf(".jscpd.json", `{"minTokens":80}`))},
		{"entries-built", "entries", en(conf(".gragas/presets/jscpd/jscpd.json", `{"minTokens":70,"minLines":7}`))},
		{"findings-planted", "findings", fi(ran(0, "", planted))},
		{"findings-clean", "findings", fi(ran(0, "", clean))},
		{"findings-failed", "findings", fi(ran(1, "Error: path does not exist: /scratch/a.ts\n", ""))},
		{"build", "build", bu(root)},
		{"build-two-folders", "build", bu(map[string]string{"": usual, "packages/a": `{"minLines":10,"minTokens":80}`})},
		{"build-left-out", "build", left},
		{"build-refused-option", "build", bu(map[string]string{"": `{"minLines":5,"minTokens":50,"mode":"weak"}`})},
		{"compare-covered", "compare", co([]wire.File{built}, file(".jscpd.json", "{\n  \"minTokens\": 50,\n  \"minLines\": 5,\n  \"silent\": true\n}\n"))},
		{"compare-weaker", "compare", co([]wire.File{built}, file(".jscpd.json", "{\n  \"minTokens\": 100,\n  \"ignore\": [\"**/*.gen.ts\"]\n}\n"))},
		{"compare-stricter-extra", "compare", co([]wire.File{built}, file("package.json", `{"name":"p","jscpd":{"minLines":3,"gitignore":true}}`))},
		{"compare-unread", "compare", co([]wire.File{built}, file(".jscpd.json", "["))},
		{"compare-missing", "compare", co(nil)},
		{"compare-spelling", "compare", co([]wire.File{built}, file(".jscpd.json", "{\n  \"min-tokens\": 500,\n  \"minLines\": \"5\"\n}\n"))},
		{"compare-unknown-keys", "compare", co([]wire.File{built}, file(".jscpd.json", "{\n  \"path\": [\"src\"],\n  \"exitCode\": 0,\n  \"notAKey\": true\n}\n"))},
		{"compare-number-left-out", "compare", low},
		{"compare-package-line", "compare", co([]wire.File{built}, file("package.json", "{\n  \"ignore\": [\"x\"],\n  \"jscpd\": {\n    \"ignore\": [\"**/*.gen.ts\"]\n  }\n}\n"))},
		// A run beside the built file, so the build golden can be read back (C23): entries takes nothing from a run.
		{"entries-read-back", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".gragas/presets/jscpd/jscpd.json", "{\n  \"minTokens\": 50,\n  \"minLines\": 5\n}\n")}, ran(0, "", clean)), Target: "source"}},
	}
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it. -update
// writes them.
func TestCases(t *testing.T) {
	for i, k := range cases() {
		t.Run(k.name, func(t *testing.T) {
			req := envelope(t, k)
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSpace(answer(t, req)), "", "  "); err != nil {
				t.Fatal(err)
			}
			pretty.WriteByte('\n')
			dir := filepath.Join(bundle, "testdata", "cases", fmt.Sprintf("%d-%s", i+1, k.op))
			files := map[string][]byte{"request.json": req, "response.json": pretty.Bytes()}
			if *update {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				for f, b := range files {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			for f, b := range files {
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

// TestManifestIsThePlugins holds the manifest's version and tool range to the bundle's and the plugin's.
func TestManifestIsThePlugins(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Version      string `json:"version"`
		ToolVersions string `json:"tool_versions"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Version != bundle || m.ToolVersions != toolVersions {
		t.Errorf("plugin.json holds %q and %q", m.Version, m.ToolVersions)
	}
}
