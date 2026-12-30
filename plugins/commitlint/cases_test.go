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
	return wire.Gathered{ToolVersion: "21.3.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func bound(severity wire.Severity, trial bool, value string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: entry, Target: "source", Severity: severity, Trial: trial, Value: wire.Value(value), Rules: []string{"git.commit.1"}}, Files: []string{}, Exempt: []string{}}
}

// linted is a run that exited with exit and printed out, with stderr beside it.
func linted(exit int, out, stderr string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(out)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

func cases() []kase {
	pl := func(for_ wire.For, round int, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Fixtures: fixtures, Round: round}
	}
	bu := func(e wire.BuildEntry, own ...wire.File) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "21.3.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}}, Own: append([]wire.File{}, own...),
			LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: presetsDir}
	}
	co := func(own ...wire.File) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "21.3.0", Packages: []wire.BuildPackage{}, Built: []wire.File{}, Own: append([]wire.File{}, own...), Results: []wire.Result{}}
	}
	own := conf(".commitlintrc.json", `{"rules":{"body-empty":[2,"never"]}}`)
	extends := conf(".commitlintrc.json", `{"extends":["`+extendLine+`"]}`)
	message := wire.Result{Kind: wire.KindRead, Files: []wire.File{file("message.txt", "feat: a thing\n")}}
	never := bound(wire.SeverityError, false, `["never"]`)
	fi := func(runs ...wire.Result) wire.FindingsRequest {
		// Round 1 holds the config's run, then one run a message.
		for i := range runs {
			runs[i].Round, runs[i].Step = 1, i
		}
		return wire.FindingsRequest{Gathered: gathered([]wire.Config{own}, runs...), Fixtures: []string{"message.txt"}}
	}
	shows := linted(0, `{"extends":[],"rules":{"body-empty":[2,"never"]}}`, "")
	left := bu(never)
	left.LeftOut = []wire.RuleLeftOut{{Rule: "git.commit.1", Folders: []string{}}}
	shown := bu(never)
	shown.Level = []wire.RuleLevel{{Rule: "git.commit.1", Folders: []string{}, Level: wire.SetReport}}
	return []kase{
		{"plan-config", "plan", pl(wire.ForConfig, 0, gathered([]wire.Config{own}))},
		{"plan-config-extends-built", "plan", pl(wire.ForConfig, 0, gathered([]wire.Config{extends}))},
		{"plan-run", "plan", pl(wire.ForRun, 0, gathered([]wire.Config{own}), "message.txt")},
		{"plan-run-lint", "plan", pl(wire.ForRun, 1, gathered([]wire.Config{own}, message), "message.txt")},
		{"plan-refused-config", "plan", pl(wire.ForConfig, 0, gathered([]wire.Config{conf(".commitlintrc.json", `{"extends":["./other.json"]}`)}))},
		{"plan-refused-fixture", "plan", pl(wire.ForRun, 0, gathered([]wire.Config{own}), "../message.txt")},
		{"build", "build", bu(never)},
		{"build-extends-package", "build", bu(never, file("package.json", `{"commitlint":{}}`))},
		{"build-trial", "build", bu(bound(wire.SeverityError, true, `["never"]`))},
		{"build-left-out", "build", left},
		{"build-report", "build", shown},
		{"build-refused-value", "build", bu(bound(wire.SeverityError, false, `["sometimes"]`))},
		{"compare-unseen", "compare", co(file(".commitlintrc.json", `{"rules":{}}`))},
		{"compare-package-without-key", "compare", co(file("package.json", `{"name":"p"}`))},
		{"findings-clean", "findings", fi(shows, linted(0, `{"valid":true,"errorCount":0,"warningCount":0,"results":[{"valid":true,"errors":[],"warnings":[],"input":"feat: a thing"}]}`, ""))},
		{"findings-failed", "findings", fi(linted(1, "", "Error: Cannot find module \"/scratch/x\"\n"), linted(1, "", ""))},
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
