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

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

// exempting is a config with one exemption of each kind, each with its reason and date.
const exempting = "[[IgnoredVulns]]\nid = \"GO-2099-0001\"\neffectiveUntil = 2099-01-01T00:00:00Z\nreason = \"an invented advisory, waiting on a fix\"\n\n" +
	"[[PackageOverrides]]\nname = \"example.test/lib\"\necosystem = \"Go\"\nignore = true\neffectiveUntil = 2099-06-30\nreason = \"a test-only dependency\"\n"

// planted is a report of one group of advisories a package matches, in the report's shape.
const planted = `{"results": [{"source": {"path": "/scratch/src/go.mod", "type": "lockfile"}, "packages": [{
 "package": {"name": "example.test/lib", "version": "1.2.0", "ecosystem": "Go"},
 "vulnerabilities": [{"id": "GO-2099-0002", "summary": "An invented flaw in lib"}],
 "groups": [{"ids": ["GO-2099-0002"], "aliases": ["GHSA-xxxx-xxxx-xxxx", "CVE-2099-0002"], "max_severity": ""}]}]}]}
`

const db = "osv-db/osv-scalibr/Go/all.zip"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "2.7.1", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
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
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Round: 0, Fixtures: fixtures}
	}
	cfg := []wire.Config{conf(configName, exempting)}
	one := func(text string) wire.Gathered { return gathered([]wire.Config{conf(configName, text)}) }
	en := func(g wire.Gathered) wire.EntriesRequest { return wire.EntriesRequest{Gathered: g, Target: "source"} }
	fd := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, have), Fixtures: []string{"src/go.mod", db}}
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForConfig, gathered(nil))},
		{"3-plan", "plan", pl(wire.ForRun, gathered(cfg), "src/go.mod", db)},
		{"4-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nid = \"GO-2099-0001\"\n"))},
		{"5-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nreason = \"no id\"\n"))},
		{"6-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nid = \"A\"\nreason = \"r\"\n[[IgnoredVulns]]\nid = \"A\"\nreason = \"r\"\n"))},
		{"7-plan", "plan", pl(wire.ForConfig, one("[[PackageOverrides]]\nname = \"x\"\nignore = true\n"))},
		{"8-plan", "plan", pl(wire.ForConfig, one("Unknown = 1\n"))},
		{"9-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf("sub/"+configName, exempting)}))},
		{"10-plan", "plan", pl(wire.ForRun, gathered(nil), "src/go.mod")},
		{"11-plan", "plan", pl(wire.ForRun, gathered(nil), db, "../outside")},
		{"12-plan", "plan", pl(wire.ForRun, gathered(nil), db, "OSV-Scanner.toml")},
		{"13-plan", "plan", wire.PlanRequest{Gathered: gathered(nil), For: wire.ForConfig, Target: "config"}},
		// A lockfile below the top folder, which only a recursing run reads.
		{"14-plan", "plan", pl(wire.ForRun, gathered(nil), "services/api/go.mod", db)},
		{"21-entries", "entries", en(gathered(nil, ran(0, "{\"results\": []}\n", "", false)))},
		{"22-entries", "entries", en(gathered(cfg, ran(0, "{\"results\": null}\n", "", false)))},
		{"23-entries", "entries", en(gathered(cfg, ran(130, "", "failed to load config\n", false)))},
		// An exit 1 that yields no finding, or a report with an advisory no finding is made of, is not a scan read whole.
		{"33-findings", "findings", fd(ran(1, "{\"results\":[{\"source\":{\"path\":\"/scratch/src/go.mod\",\"type\":\"lockfile\"},\"packages\":[{\"package\":{\"name\":\"example.test/lib\",\"version\":\"1.2.0\",\"ecosystem\":\"Go\"},\"vulnerabilities\":[{\"id\":\"GO-2099-0002\"}],\"groups\":[{\"ids\":[]}]}]}]}\n", "", false))},
		{"34-findings", "findings", fd(ran(1, "{\"results\":[{\"source\":{\"path\":\"/scratch/src/go.mod\",\"type\":\"lockfile\"},\"packages\":[{\"package\":{\"name\":\"example.test/lib\",\"version\":\"1.2.0\",\"ecosystem\":\"Go\"},\"vulnerabilities\":[{\"id\":\"GO-2099-0002\"},{\"id\":\"GO-2099-0003\"}],\"groups\":[{\"ids\":[\"GO-2099-0002\"]}]}]}]}\n", "", false))},
		{"35-findings", "findings", fd(ran(1, "{\"results\":[]}\n", "", false))},
		{"25-findings", "findings", fd(ran(0, "{\"results\": []}\n", "", false))},
		{"26-findings", "findings", fd(ran(1, planted, "", false))},
		{"27-findings", "findings", fd(ran(127, "", "no offline database\n", false))},
		{"28-findings", "findings", fd(ran(1, planted[:80], "", true))},
		{"29-findings", "findings", fd(ran(1, strings.ReplaceAll(planted, "/scratch/src/go.mod", "/elsewhere/go.mod"), "", false))},
		{"30-findings", "findings", fd(ran(0, "{}\n", "", false))},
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

// TestCases holds the committed cases to the requests this file makes and the plugin's answers to them; -update
// writes them.
func TestCases(t *testing.T) {
	for _, k := range cases() {
		t.Run(k.name, func(t *testing.T) {
			req := envelope(t, k)
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, bytes.TrimSpace(answer(t, req)), "", "  "); err != nil {
				t.Fatal(err)
			}
			pretty.WriteByte('\n')
			dir := filepath.Join(bundle, "testdata", "cases", k.name)
			if *update {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
				if *update {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
					continue
				}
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

func manifest(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestManifestDigest holds manifest.json's wasm to the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "sha256:" + hex.EncodeToString(sum[:])
	if got := manifest(t)["wasm"]; got != want {
		t.Fatalf("manifest.json carries %v, not %q: rebuild plugin.wasm and write its digest", got, want)
	}
}

// TestRangeIsTheManifests holds the guard's range to the manifest's tool_versions and its program grant.
func TestRangeIsTheManifests(t *testing.T) {
	m := manifest(t)
	progs, _ := m["programs"].([]any)
	if len(progs) != 1 {
		t.Fatalf("want one program grant, got %v", progs)
	}
	g, _ := progs[0].(map[string]any)
	if !reflect.DeepEqual([]any{m["tool_versions"], g["versions"]}, []any{toolVersions, toolVersions}) {
		t.Fatalf("manifest.json carries %v and %v, want %q", m["tool_versions"], g["versions"], toolVersions)
	}
}

// TestNoCodeRuns: osv-scanner reads its config and the project as data, so the manifest names no code config. Call
// analysis runs the project's toolchain (on by default for Go, and for Rust it runs a build script), so every run
// switches all of it off and none asks for it.
func TestNoCodeRuns(t *testing.T) {
	if got := manifest(t)["code_configs"]; !reflect.DeepEqual(got, []any{}) {
		t.Errorf("manifest.json code_configs is %v, want []", got)
	}
	if got := manifest(t)["config_loads_code"]; got != false {
		t.Errorf("manifest.json config_loads_code is %v, want false", got)
	}
	runs := false
	for _, k := range cases() {
		if k.op != "plan" {
			continue
		}
		got := answer(t, envelope(t, k))
		var res wire.Response
		if err := json.Unmarshal(got, &res); err != nil {
			t.Fatal(err)
		}
		if res.Error != nil {
			continue // a refused plan runs nothing
		}
		var planned wire.PlanResponse
		if err := json.Unmarshal(res.OK, &planned); err != nil {
			t.Fatal(err)
		}
		for _, s := range planned.Steps {
			if s.Run == nil {
				continue
			}
			runs = true
			var flags []string
			for _, a := range s.Run.Argv {
				if strings.Contains(a, "call-analysis") {
					flags = append(flags, a)
				}
			}
			if !slices.Equal(flags, []string{"--no-call-analysis=all"}) {
				t.Errorf("%s: the run's call analysis flags are %q, want --no-call-analysis=all alone", k.name, flags)
			}
		}
	}
	if !runs {
		t.Fatal("no plan case holds a run")
	}
}
