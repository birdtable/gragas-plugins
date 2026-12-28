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

const own = `{"source":["package.json","packages/*/package.json"]}`

// line is one line of `syncpack json`, as syncpack 15.5.0 printed it, with the scratch folder as /scratch.
func line(dependency, file, code, status, severity, actual, expected string) string {
	return `{"dependency":"` + dependency + `","dependencyGroup":"` + dependency + `","dependencyType":"prod","package":"/scratch/` + file + `","property":["dependencies"],"strategy":"VersionsByName","versionGroup":"HighestSemver","preferredSemverRange":null,"statusCode":"` + code + `","statusType":"` + status + `","severity":"` + severity + `","actual":{"raw":"` + actual + `","type":"exact"},"expected":{"raw":"` + expected + `","type":"exact"}}` + "\n"
}

// planted and clean are the report over two packages that disagree on lodash and on a local package, and over one that
// agrees; suspect is a pinned group syncpack will not apply to a local package.
var (
	// Each report has a line of each fixture: a file with none was not read.
	clean = line("lodash", "package.json", "IsHighestOrLowestSemver", "Valid", "none", "4.17.21", "4.17.21") +
		line("lodash", "packages/a/package.json", "IsHighestOrLowestSemver", "Valid", "none", "4.17.21", "4.17.21") +
		line("lodash", "packages/b/package.json", "IsHighestOrLowestSemver", "Valid", "none", "4.17.21", "4.17.21")
	planted = clean +
		line("a", "packages/b/package.json", "DiffersToLocal", "Fixable", "fix", "^0.9.0", "1.0.0") +
		line("lodash", "packages/a/package.json", "DiffersToHighestOrLowestSemver", "Fixable", "fix", "4.17.20", "4.17.21")
	suspect = clean + line("a", "packages/a/package.json", "RefuseToPinLocal", "Suspect", "warn", "1.0.0", "2.0.0")
)

// probed is what syncpack 15.5.0 printed for the probe package a config read places.
const probed = `{"dependency":"probe","dependencyGroup":"probe","dependencyType":"local","package":"/scratch/package.json","property":["version"],"strategy":"NameAndVersionProps","versionGroup":"HighestSemver","preferredSemverRange":null,"statusCode":"IsLocalAndValid","statusType":"Valid","severity":"none","actual":{"raw":"0.0.0","type":"exact"},"expected":{"raw":"0.0.0","type":"exact"}}` + "\n"

// refused is what syncpack 15.5.0 printed, on stderr with exit 1 and nothing on stdout, for a config it cannot load.
const refused = "✗ Could not load config from cfg.json:\n\nConfig property 'nope' is not recognised\n"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "15.5.0", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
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
	cfg := []wire.Config{conf(".syncpackrc.json", own)}
	one := func(name, text string) wire.PlanRequest {
		return pl(wire.ForConfig, gathered([]wire.Config{conf(name, text)}))
	}
	fx := []string{"package.json", "packages/a/package.json", "packages/b/package.json"}
	en := func(g wire.Gathered) wire.EntriesRequest { return wire.EntriesRequest{Gathered: g, Target: "source"} }
	fi := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, have), Fixtures: fx}
	}
	ok := ran(0, clean, "", false)
	entry := func(key string, severity wire.Severity, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	}
	bound := entry("DiffersToHighestOrLowestSemver", wire.SeverityError, "supply.install.9")
	pkgs := func(entries ...wire.BuildEntry) []wire.BuildPackage {
		return []wire.BuildPackage{{Folder: "", Tags: []string{}, Entries: entries}}
	}
	file := func(name, text string) []wire.File {
		return []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(text)}}}
	}
	mine := func(text string) []wire.File { return file("project.json", text) }
	bu := func(own []wire.File, entries ...wire.BuildEntry) wire.BuildRequest {
		return wire.BuildRequest{ToolVersion: "15.3.3", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: pkgs(entries...), Own: append([]wire.File{}, own...), LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/syncpack"}
	}
	left := bu(nil, bound)
	left.LeftOut = []wire.RuleLeftOut{{Rule: "supply.install.9", Folders: []string{}}}
	co := func(built string, own []wire.File, entries ...wire.BuildEntry) wire.CompareRequest {
		b := []wire.File{}
		if built != "" {
			b = file(".gragas/presets/syncpack/syncpackrc.json", built)
		}
		return wire.CompareRequest{ToolVersion: "15.3.3", Packages: pkgs(entries...), Built: b, Own: append([]wire.File{}, own...), Results: []wire.Result{}}
	}
	ignored := "{\n  \"versionGroups\": [\n    {\n      \"dependencies\": [\"react\"],\n      \"isIgnored\": true\n    }\n  ]\n}\n"
	return []kase{
		{"plan-config", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"plan-config-none", "plan", pl(wire.ForConfig, gathered(nil))},
		{"plan-run", "plan", pl(wire.ForRun, gathered(cfg), fx...)},
		{"plan-run-no-manifest", "plan", pl(wire.ForRun, gathered(nil), "packages/a/package.json")},
		{"plan-refused-code", "plan", one(".syncpackrc.js", "module.exports = {}\n")},
		{"plan-refused-comment", "plan", one(".syncpackrc", "// groups\n{}\n")},
		{"plan-refused-outside", "plan", one(".syncpackrc.json", `{"source":["packages/{a,..}/*/package.json"]}`)},
		{"plan-refused-source", "plan", one(".syncpackrc.json", `{"source":"package.json"}`)},
		{"plan-refused-two", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".syncpackrc", own), conf(".syncpackrc.json", own)}))},
		{"plan-refused-no-data", "plan", pl(wire.ForConfig, gathered([]wire.Config{{Path: ".syncpackrc.json"}}))},
		{"plan-refused-fixture", "plan", pl(wire.ForRun, gathered(cfg), "../package.json")},
		{"plan-refused-fixture-config", "plan", pl(wire.ForRun, gathered(cfg), ".SyncpackRC.json")},
		{"plan-refused-no-fixtures", "plan", pl(wire.ForRun, gathered(cfg))},
		{"entries", "entries", en(gathered(cfg, ran(0, probed, "", false)))},
		{"entries-not-loaded", "entries", en(gathered(cfg, ran(1, "", refused, false)))},
		{"entries-no-run", "entries", en(gathered(cfg))},
		{"findings-planted", "findings", fi(ran(1, planted, "✗ Issues found\n", false))},
		{"findings-warning", "findings", fi(ran(0, suspect, "", false))},
		{"findings-clean", "findings", fi(ok)},
		{"findings-failed", "findings", fi(ran(1, "", refused, false))},
		{"findings-cut", "findings", fi(ran(1, planted[:200], "", true))},
		{"findings-outside", "findings", fi(ran(1, line("a", "packages/c/package.json", "IsBanned", "Fixable", "fix", "1.0.0", ""), "✗ Issues found\n", false))},
		{"findings-unknown-code", "findings", fi(ran(1, line("a", "package.json", "IsGhost", "Fixable", "fix", "1.0.0", ""), "✗ Issues found\n", false))},
		{"findings-not-a-report", "findings", fi(ran(1, "Usage: syncpack\n", "✗ Issues found\n", false))},
		{"build", "build", bu(nil, bound)},
		{"build-own", "build", bu(mine(`{"versionGroups":[{"dependencies":["react"],"pinVersion":"19.0.0"}]}`), bound)},
		{"build-strict", "build", bu(nil, entry("RefuseToPinLocal", wire.SeverityError, "supply.install.9"))},
		{"build-left-out", "build", left},
		{"build-refused-key", "build", bu(nil, entry("IsLocalAndValid", wire.SeverityError, "supply.install.9"))},
		{"build-refused-weakened", "build", bu(mine(ignored), bound)},
		{"compare", "compare", co("{}\n", mine(`{"versionGroups":[{"dependencies":["react"],"pinVersion":"19.0.0"}]}`), bound)},
		{"compare-weaker", "compare", co("{}\n", mine(ignored), bound)},
		{"compare-weaker-warn", "compare", co("{}\n", mine(`{"versionGroups":[{"severity":{"DiffersToHighestOrLowestSemver":"warn"}}]}`), bound)},
		{"compare-negated-source", "compare", co("{}\n", mine(`{"source":["package.json","!packages/a/package.json"]}`), bound)},
		{"compare-source", "compare", co("{}\n", mine(own), bound)},
		{"compare-missing", "compare", co(ignored, nil, bound)},
		{"compare-unread", "compare", co("{}\n", mine(`{"skipPackages":["a"]}`), bound)},
		// The allowlist: one key the plugin does not know, then keys and values that weaken a check.
		{"plan-refused-unknown-key", "plan", one(".syncpackrc.json", `{"skipPackages":["packages/a"]}`)},
		{"plan-refused-ignored", "plan", one(".syncpackrc.json", `{"versionGroups":[{"dependencies":["react"],"isIgnored":true}]}`)},
		{"plan-refused-warn", "plan", one(".syncpackrc.json", `{"versionGroups":[{"severity":{"DiffersToHighestOrLowestSemver":"warn"}}]}`)},
		{"plan-refused-policy", "plan", one(".syncpackrc.json", `{"versionGroups":[{"policy":"sameRange"}]}`)},
		{"plan-refused-semver-ignored", "plan", one(".syncpackrc.json", `{"semverGroups":[{"isIgnored":true}]}`)},
		{"plan-refused-negated-source", "plan", one(".syncpackrc.json", `{"source":["package.json","!packages/a/package.json"]}`)},
		{"entries-strict", "entries", en(gathered([]wire.Config{conf(".syncpackrc.json", `{"strict":true}`)}, ran(0, probed, "", false)))},
		{"entries-raised", "entries", en(gathered([]wire.Config{conf(".syncpackrc.json", `{"versionGroups":[{"pinVersion":"1.0.0","severity":{"RefuseToPinLocal":"error"}}]}`)}, ran(0, probed, "", false)))},
		// A version group claims by name or everything: any other selector splits what is compared.
		{"plan-refused-packages", "plan", one(".syncpackrc.json", `{"versionGroups":[{"packages":["a"]}]}`)},
		{"plan-refused-dependency-types", "plan", one(".syncpackrc.json", `{"versionGroups":[{"dependencyTypes":["dev"]}]}`)},
		{"plan-refused-specifier-types", "plan", one(".syncpackrc.json", `{"versionGroups":[{"specifierTypes":["exact"]}]}`)},
		{"plan-refused-raised-in-part", "plan", one(".syncpackrc.json", `{"versionGroups":[{"dependencies":["react"],"severity":{"RefuseToPinLocal":"error"}}]}`)},
		{"plan-config-by-name", "plan", one(".syncpackrc.json", `{"versionGroups":[{"dependencies":["react"],"label":"react"}]}`)},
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
