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
	entry := func(key, rule string, severity wire.Severity) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	}
	// bound is what the rulebook asks of knip.
	bound := []wire.BuildEntry{
		entry("binaries", "supply.install.8", wire.SeverityError),
		entry("dependencies", "code.deadcode.1", wire.SeverityError),
		entry("devDependencies", "code.deadcode.1", wire.SeverityError),
		entry("unlisted", "supply.install.8", wire.SeverityError),
	}
	root := func(entries ...wire.BuildEntry) []wire.BuildPackage {
		return []wire.BuildPackage{{Folder: "", Tags: []string{}, Entries: append([]wire.BuildEntry{}, entries...)}}
	}
	file := func(path, text string) []wire.File {
		return []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}
	}
	bd := func(packages []wire.BuildPackage, own []wire.File) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "6.56.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: packages, Own: append([]wire.File{}, own...), LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
	}
	const placed = `{"rules":{"binaries":"error","dependencies":"error","devDependencies":"error","unlisted":"error"}}`
	cm := func(built, own []wire.File) wire.CompareRequest {
		return wire.CompareRequest{ToolVersion: "6.56.0", Packages: root(bound...), Built: append([]wire.File{}, built...), Own: append([]wire.File{}, own...), Results: []wire.Result{}}
	}
	built := file(".gragas/presets/knip/knip.json", placed)
	left := bd(root(bound...), nil)
	left.LeftOut = []wire.RuleLeftOut{{Rule: "code.deadcode.1", Folders: []string{}, Until: "2027-01-31"}}
	left.Level = []wire.RuleLevel{{Rule: "supply.install.8", Level: wire.SetWarn, Folders: []string{}}}
	folders := append(root(bound...), wire.BuildPackage{Folder: "web", Tags: []string{}, Entries: []wire.BuildEntry{entry("exports", "code.deadcode.1", wire.SeverityError)}})
	valued := entry("files", "code.deadcode.1", wire.SeverityError)
	valued.Value = wire.Value(`1`)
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
		// A fixture knip does not read by itself, with no issue, is not a clean one.
		{"findings-unread-fixture", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ok), Fixtures: append([]string{"src/page.vue"}, fx...)}},
		{"entries-not-loaded", "entries", en(gathered(cfg, ran(2, "", refused, false)))},
		{"entries-no-run", "entries", en(gathered(cfg))},
		{"findings-planted", "findings", fi(ran(1, planted, "", false))},
		{"findings-clean", "findings", fi(ok)},
		{"findings-failed", "findings", fi(ran(2, "", refused, false))},
		{"findings-cut", "findings", fi(ran(1, planted[:200], "", true))},
		{"findings-outside", "findings", fi(ran(1, `{"issues":[{"file":"src/elsewhere.ts","files":[{"name":"src/elsewhere.ts"}]}]}`, "", false))},
		{"findings-unknown-type", "findings", fi(ran(1, `{"issues":[{"file":"src/index.ts","ghosts":[{"name":"x"}]}]}`, "", false))},
		{"findings-duplicates", "findings", fi(ran(1, `{"issues":[{"file":"src/used.ts","duplicates":[[{"name":"a","line":4,"col":14},{"name":"b","line":5,"col":14}]]}]}`, "", false))},
		{"build", "build", bd(root(bound...), nil)},
		{"build-own", "build", bd(root(bound...), file("project.json", own))},
		{"build-cycles", "build", bd(root(entry("cycles", "code.deadcode.1", wire.SeverityError), entry("nsExports", "code.deadcode.1", wire.SeverityWarning)), nil)},
		{"build-dev-alone", "build", bd(root(entry("devDependencies", "code.deadcode.1", wire.SeverityError)), nil)},
		{"build-left-out", "build", left},
		{"build-folders", "build", bd(folders, nil)},
		{"build-refused-key", "build", bd(root(entry("export", "code.deadcode.1", wire.SeverityError)), nil)},
		{"build-refused-severity", "build", bd(root(entry("files", "code.deadcode.1", wire.SeverityInfo)), nil)},
		{"build-refused-value", "build", bd(root(valued), nil)},
		{"build-refused-own", "build", bd(root(bound...), file("project.json", `{"ignore":["dist/**"]}`))},
		// A right project holds, a weaker value is a finding, and a missing config says so.
		{"compare", "compare", cm(built, file("project.json", own))},
		{"compare-weaker", "compare", cm(built, file("project.json", "{\n  \"rules\": {\n    \"unlisted\": \"warn\",\n    \"dependencies\": \"off\",\n    \"files\": \"error\"\n  },\n  \"exclude\": [\"binaries\"]\n}\n"))},
		{"compare-include", "compare", cm(built, file("project.json", `{"include":["files"]}`))},
		{"compare-missing", "compare", cm(nil, nil)},
		{"compare-workspaces", "compare", cm(built, file("project.json", "{\n  \"paths\": {\"@/*\": [\"src/*\"]},\n  \"workspaces\": {\"web\": {\"project\": [\"src/**/*.ts\"]}}\n}\n"))},
		{"compare-unread", "compare", cm(built, file("project.json", `{"ignoreDependencies":["left-pad"]}`))},
		// The allowlist: one key the plugin does not know, then keys and patterns that weaken a check.
		{"plan-refused-unknown-key", "plan", one("knip.json", `{"skipFiles":["src/**"]}`)},
		{"plan-refused-ignore", "plan", one("knip.json", `{"ignoreDependencies":["left-pad"]}`)},
		{"plan-refused-workspace-ignore", "plan", one("knip.json", `{"workspaces":{"web":{"ignore":["**"]}}}`)},
		{"plan-refused-negated-project", "plan", one("knip.json", `{"project":["src/**","!src/legacy/**"]}`)},
		{"plan-refused-backslash", "plan", one("knip.json", `{"entry":["..\\other\\index.ts"]}`)},
		{"plan-refused-suppressions", "plan", pl(wire.ForRun, gathered(cfg), "web/.Knip-Suppressions.json")},
		{"findings-suppressed", "findings", fi(ran(0, `{"issues":[],"suppressed":[{"file":"src/used.ts","exports":[{"name":"spare","line":2,"col":14}]}]}`, "", false))},
		// The second round of a config read: the run beside the project's package.json, or beside a probe where it has none.
		{"plan-config-beside", "plan", second(manifestRead(`{"name":"a","version":"1.0.0"}`))},
		{"plan-config-probe", "plan", second(manifestRead())},
		{"plan-config-refused-member", "plan", second(manifestRead(weakening))},
		{"plan-config-refused-not-object", "plan", second(manifestRead("[]"))},
		// A run beside the file two folders build, so C23 reads that golden back.
		{"entries-read-back", "entries", en(gathered([]wire.Config{conf("knip.json", "{\n  \"rules\": {\n    \"binaries\": \"error\",\n    \"catalog\": \"off\",\n    \"catalogReferences\": \"off\",\n    \"dependencies\": \"error\",\n    \"devDependencies\": \"error\",\n    \"duplicates\": \"off\",\n    \"enumMembers\": \"off\",\n    \"exports\": \"error\",\n    \"files\": \"off\",\n    \"namespaceMembers\": \"off\",\n    \"optionalPeerDependencies\": \"off\",\n    \"subpaths\": \"off\",\n    \"types\": \"off\",\n    \"unlisted\": \"error\",\n    \"unresolved\": \"off\"\n  }\n}\n")}, ok))},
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it: the planted
// run, its clean control, each refusal and the build and compare of the bundle. -update writes them.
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
