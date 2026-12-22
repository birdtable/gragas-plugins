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

const bundle = "3.0.0"

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

const own = `{"entry":["src/index.ts"],"project":["src/**/*.ts"]}`

const ownRules = `{"entry":["src/index.ts"],"rules":{"duplicates":"off","types":"warn"},"exclude":["binaries"]}`

// planted and clean are what knip 6.56.0 printed over a fixture with an unused file, an unused dependency, an unlisted
// import and an unused export, and over one with none.
const planted = `{"issues":[{"file":"src/orphan.ts","binaries":[],"catalog":[],"catalogReferences":[],"dependencies":[],"devDependencies":[],"duplicates":[],"enumMembers":[],"exports":[],"files":[{"name":"src/orphan.ts"}],"namespaceMembers":[],"optionalPeerDependencies":[],"subpaths":[],"types":[],"unlisted":[],"unresolved":[]},{"file":"package.json","binaries":[],"catalog":[],"catalogReferences":[],"dependencies":[{"name":"lodash","line":1,"col":69,"pos":68}],"devDependencies":[],"duplicates":[],"enumMembers":[],"exports":[],"files":[],"namespaceMembers":[],"optionalPeerDependencies":[],"subpaths":[],"types":[],"unlisted":[],"unresolved":[]},{"file":"src/index.ts","binaries":[],"catalog":[],"catalogReferences":[],"dependencies":[],"devDependencies":[],"duplicates":[],"enumMembers":[],"exports":[],"files":[],"namespaceMembers":[],"optionalPeerDependencies":[],"subpaths":[],"types":[],"unlisted":[{"name":"chalk","line":1,"col":19,"pos":18}],"unresolved":[]},{"file":"src/used.ts","binaries":[],"catalog":[],"catalogReferences":[],"dependencies":[],"devDependencies":[],"duplicates":[],"enumMembers":[],"exports":[{"name":"spare","line":2,"col":14,"pos":36}],"files":[],"namespaceMembers":[],"optionalPeerDependencies":[],"subpaths":[],"types":[],"unlisted":[],"unresolved":[]}],"suppressed":[]}
`

const clean = "{\"issues\":[],\"suppressed\":[]}\n"

// refused is what knip 6.56.0 printed, on stderr with exit 2, for a config it cannot load.
const refused = "ERROR: Invalid input (location: rules, expected: record)\n"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "6.56.0", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
}

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func ran(exit int, stdout, stderr string, cut bool) wire.Result {
	return wire.Result{Round: 0, Step: 0, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

type kase struct {
	name, op string
	body     any
}

func cases() []kase {
	pl := func(for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Fixtures: fixtures}
	}
	cfg := []wire.Config{conf("knip.json", own)}
	second := func(r wire.Result) wire.PlanRequest {
		req := pl(wire.ForConfig, gathered(cfg, r))
		req.Round = 1
		return req
	}
	one := func(name, text string) wire.PlanRequest {
		return pl(wire.ForConfig, gathered([]wire.Config{conf(name, text)}))
	}
	fx := []string{"package.json", "src/index.ts", "src/used.ts", "src/orphan.ts"}
	en := func(g wire.Gathered) wire.EntriesRequest { return wire.EntriesRequest{Gathered: g, Target: "source"} }
	fi := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, have), Fixtures: fx}
	}
	ok := ran(0, clean, "", false)
	old := gathered(cfg, ran(0, "{\"issues\":[]}\n", "", false))
	old.ToolVersion = "6.44.1"
	entry := func(key string, severity wire.Severity) wire.PresetEntry {
		return wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{"code.deadcode.1"}}
	}
	pr := func(entries ...wire.PresetEntry) wire.PresetRequest {
		return wire.PresetRequest{ToolVersion: "6.56.0", Mark: "", Inputs: []wire.File{}, Entries: append([]wire.PresetEntry{}, entries...)}
	}
	file := func(text string) []wire.File {
		return []wire.File{{Path: "knip.json", Data: wire.Bytes{Data: []byte(text)}}}
	}
	merge := func(preset string, project []wire.File) wire.MergeRequest {
		return wire.MergeRequest{ToolVersion: "6.56.0", Preset: file(preset), Project: project}
	}
	const shipped = `{"rules":{"exports":"error","files":"error","types":"warn"}}`
	valued := entry("files", wire.SeverityError)
	valued.Value = wire.Value(`1`)
	optioned := entry("files", wire.SeverityError)
	optioned.Options = wire.Value(`{"a":1}`)
	secondRun := ran(0, clean, "", false)
	secondRun.Round = 1
	return []kase{
		{"plan-config", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"plan-config-none", "plan", pl(wire.ForConfig, gathered(nil))},
		{"plan-run", "plan", pl(wire.ForRun, gathered(cfg), fx...)},
		{"plan-run-no-manifest", "plan", pl(wire.ForRun, gathered(nil), "src/index.ts")},
		{"plan-refused-code", "plan", one("knip.config.ts", "export default {}\n")},
		{"plan-refused-comment", "plan", one("knip.json", "// entry points\n{}\n")},
		{"plan-refused-preprocessor", "plan", one("knip.json", `{"preprocessor":"./scripts/drop.js"}`)},
		{"plan-refused-outside", "plan", one("knip.json", `{"workspaces":{"web":{"entry":["../../other/index.ts"]}}}`)},
		{"plan-refused-two", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf("knip.json", own), conf(".knip.json", own)}))},
		{"plan-refused-rule", "plan", one("knip.json", `{"rules":{"export":"off"}}`)},
		{"plan-refused-include", "plan", one("knip.json", `{"include":["export"]}`)},
		{"plan-refused-no-data", "plan", pl(wire.ForConfig, gathered([]wire.Config{{Path: "knip.json"}}))},
		{"plan-refused-fixture", "plan", pl(wire.ForRun, gathered(cfg), "../outside.ts")},
		{"plan-refused-fixture-config", "plan", pl(wire.ForRun, gathered(cfg), "KNIP.json")},
		{"plan-refused-no-fixtures", "plan", pl(wire.ForRun, gathered(cfg))},
		{"entries-default", "entries", en(gathered(nil, ok))},
		{"entries-rules", "entries", en(gathered([]wire.Config{conf("knip.json", ownRules)}, ran(1, planted, "", false)))},
		{"entries-include", "entries", en(gathered([]wire.Config{conf("knip.json", `{"include":["dependencies","unlisted"],"rules":{"unlisted":"warn"}}`)}, ok))},
		{"entries-namespace", "entries", en(gathered([]wire.Config{conf("knip.json", `{"include":["nsExports"]}`)}, ok))},
		{"entries-old-release", "entries", en(old)},
		{"entries-not-loaded", "entries", en(gathered(cfg, ran(2, "", refused, false)))},
		{"entries-no-run", "entries", en(gathered(cfg))},
		{"findings-planted", "findings", fi(ran(1, planted, "", false))},
		{"findings-clean", "findings", fi(ok)},
		{"findings-failed", "findings", fi(ran(2, "", refused, false))},
		{"findings-cut", "findings", fi(ran(1, planted[:200], "", true))},
		{"findings-outside", "findings", fi(ran(1, `{"issues":[{"file":"src/elsewhere.ts","files":[{"name":"src/elsewhere.ts"}]}]}`, "", false))},
		{"findings-unknown-type", "findings", fi(ran(1, `{"issues":[{"file":"src/index.ts","ghosts":[{"name":"x"}]}]}`, "", false))},
		{"findings-duplicates", "findings", fi(ran(1, `{"issues":[{"file":"src/used.ts","duplicates":[[{"name":"a","line":4,"col":14},{"name":"b","line":5,"col":14}]]}]}`, "", false))},
		{"preset", "preset", pr(entry("exports", wire.SeverityError), entry("files", wire.SeverityError), entry("types", wire.SeverityWarning))},
		{"preset-cycles", "preset", pr(entry("cycles", wire.SeverityError), entry("nsExports", wire.SeverityWarning))},
		{"preset-refused-key", "preset", pr(entry("export", wire.SeverityError))},
		{"preset-refused-severity", "preset", pr(entry("files", wire.SeverityInfo))},
		{"preset-refused-value", "preset", pr(valued)},
		{"preset-refused-options", "preset", pr(optioned)},
		{"merge", "merge", merge(shipped, file(`{"entry":["src/main.tsx"],"project":["src/**"]}`))},
		{"merge-none", "merge", merge(shipped, nil)},
		{"merge-weakened", "merge", merge(shipped, file(`{"rules":{"exports":"off","types":"error"},"exclude":["files"]}`))},
		{"merge-refused", "merge", merge(shipped, file(`{"rules":`))},
		{"preset-cycles-subpaths", "preset", pr(entry("cycles", wire.SeverityError), entry("subpaths", wire.SeverityError))},
		{"preset-refused-dev-without-dependencies", "preset", pr(wire.PresetEntry{Key: "dependencies", Target: "source", Off: true, Rules: []string{"code.deadcode.1"}}, entry("devDependencies", wire.SeverityError))},
		{"merge-include", "merge", merge(shipped, file(`{"include":["files"]}`))},
		// The allowlist: one key the plugin does not know, then keys and patterns that weaken a check.
		{"plan-refused-unknown-key", "plan", one("knip.json", `{"skipFiles":["src/**"]}`)},
		{"plan-refused-ignore", "plan", one("knip.json", `{"ignoreDependencies":["left-pad"]}`)},
		{"plan-refused-workspace-ignore", "plan", one("knip.json", `{"workspaces":{"web":{"ignore":["**"]}}}`)},
		{"plan-refused-negated-project", "plan", one("knip.json", `{"project":["src/**","!src/legacy/**"]}`)},
		{"plan-refused-backslash", "plan", one("knip.json", `{"entry":["..\\other\\index.ts"]}`)},
		{"plan-refused-suppressions", "plan", pl(wire.ForRun, gathered(cfg), "web/.Knip-Suppressions.json")},
		{"findings-suppressed", "findings", fi(ran(0, `{"issues":[],"suppressed":[{"file":"src/used.ts","exports":[{"name":"spare","line":2,"col":14}]}]}`, "", false))},
		{"merge-refused-ignore", "merge", merge(shipped, file(`{"ignore":["dist/**"]}`))},
		// The second round of a config read: the run beside the project's package.json, or beside a probe where it has none.
		{"plan-config-beside", "plan", second(manifestRead(`{"name":"a","version":"1.0.0"}`))},
		{"plan-config-probe", "plan", second(manifestRead())},
		{"plan-config-refused-member", "plan", second(manifestRead(weakening))},
		{"plan-config-refused-not-object", "plan", second(manifestRead("[]"))},
		// What a config read gathers, the read and then the run of the next round, refused for the member.
		{"entries-config-refused-member", "entries", en(gathered(cfg, manifestRead(weakening), secondRun))},
	}
}

func envelope(t *testing.T, k kase) []byte {
	t.Helper()
	body, err := json.Marshal(k.body)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(wire.Request{Contract: 3, Features: []string{}, Op: k.op, Body: body}, "", "  ")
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it: the planted
// run, its clean control, each refusal and the preset and merge of the bundle. -update writes them.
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
