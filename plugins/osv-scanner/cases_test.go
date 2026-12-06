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

const bundle = "1.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

// own is a config with one ignored advisory (an invented id), one package override that ignores a package, and a
// date as a date-time and as a date.
const own = `[[IgnoredVulns]]
id = "GO-2099-0001"
effectiveUntil = 2099-01-01T00:00:00Z
reason = "an invented advisory, waiting on a fix"

[[PackageOverrides]]
name = "example.test/lib"
ecosystem = "Go"
ignore = true
effectiveUntil = 2099-06-30
reason = "a test-only dependency"
`

// planted is the report of a run over a snapshot that holds one invented advisory, GO-2099-0002, for a package of
// the planted go.mod: one group, with aliases.
const planted = `{
  "results": [
    {
      "source": {"path": "/scratch/src/go.mod", "type": "lockfile"},
      "packages": [
        {
          "package": {"name": "example.test/lib", "version": "1.2.0", "ecosystem": "Go"},
          "vulnerabilities": [
            {"id": "GO-2099-0002", "aliases": ["CVE-2099-0002", "GHSA-xxxx-xxxx-xxxx"], "summary": "An invented flaw in lib"}
          ],
          "groups": [{"ids": ["GO-2099-0002"], "aliases": ["GHSA-xxxx-xxxx-xxxx", "CVE-2099-0002"], "max_severity": ""}]
        }
      ]
    }
  ],
  "experimental_config": {"licenses": {"summary": false, "allowlist": null}}
}
`

const clean = `{"results": null, "experimental_config": {"licenses": {"summary": false, "allowlist": null}}}` + "\n"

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
	// A run result carries cut, false or true, as the engine sends it (check C6).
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
	cfg := []wire.Config{conf("osv-scanner.toml", own)}
	one := func(text string) wire.Gathered { return gathered([]wire.Config{conf("osv-scanner.toml", text)}) }
	snap := "osv-db/osv-scalibr/Go/all.zip"
	fx := []string{"src/go.mod", snap}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForConfig, gathered(nil))},
		{"3-plan", "plan", pl(wire.ForRun, gathered(cfg), fx...)},
		{"4-plan", "plan", pl(wire.ForRun, gathered(nil), fx...)},
		// Refusals: a run with no snapshot, with no fixture, a fixture that is the config, and unsafe paths.
		{"5-plan", "plan", pl(wire.ForRun, gathered(cfg), "src/go.mod")},
		{"6-plan", "plan", pl(wire.ForRun, gathered(cfg))},
		{"7-plan", "plan", pl(wire.ForRun, gathered(cfg), "src/go.mod", snap, "OSV-Scanner.toml")},
		{"8-plan", "plan", pl(wire.ForRun, gathered(cfg), "../outside.txt", snap)},
		{"9-plan", "plan", pl(wire.ForRun, gathered(cfg), "src/go.mod", "osv-db/osv-scanner/Go/all.zip")},
		// A config osv-scanner would not load, or that exempts with no why.
		{"10-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nreason = \"no id\"\n"))},
		{"11-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nid = \"GO-2099-0001\"\n"))},
		{"12-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns]]\nid = \"GO-2099-0001\"\nreason = \"a\"\n[[IgnoredVulns]]\nid = \"GO-2099-0001\"\nreason = \"b\"\n"))},
		{"13-plan", "plan", pl(wire.ForConfig, one("[[PackageOverrides]]\nname = \"x\"\nignore = true\n"))},
		{"14-plan", "plan", pl(wire.ForConfig, one("[[PackageOverrides]]\nname = \"x\"\nvulnerability.ignore = true\n"))},
		{"15-plan", "plan", pl(wire.ForConfig, one("NoSuchKey = 1\n"))},
		{"16-plan", "plan", pl(wire.ForConfig, one("[[IgnoredVulns\n"))},
		{"17-plan", "plan", pl(wire.ForConfig, one("[[PackageOverrides]]\nname = \"x\"\nlicense.ignore = true\nreason = \"r\"\n"))},
		{"18-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf("sub/osv-scanner.toml", own)}))},
		{"19-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf("osv-scanner.toml", own), conf("osv-scanner.toml", own)}))},
		{"20-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{{Path: "osv-scanner.toml"}}))},
		{"21-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "config"}},
		{"22-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, clean, "", false)), Target: "source"}},
		{"23-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, ran(0, clean, "", false)), Target: "source"}},
		{"24-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(130, "", "Ignored invalid config file\n", false)), Target: "source"}},
		{"25-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg), Target: "source"}},
		// Planted: one group is one finding. Control: a clean scan. Then the runs that did not finish.
		{"26-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(1, planted, "", false)), Fixtures: fx}},
		{"27-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, clean, "", false)), Fixtures: fx}},
		{"28-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(127, "", "Failed to read the database\n", false)), Fixtures: fx}},
		{"29-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(1, planted[:120], "", true)), Fixtures: fx}},
		{"30-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(1, planted, "", false)), Fixtures: []string{"other/go.mod", snap}}},
		{"31-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, "null\n", "", false)), Fixtures: fx}},
		{"32-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(128, "", "No package sources found\n", false)), Fixtures: fx}},
	}
}

func envelope(t *testing.T, k kase) []byte {
	t.Helper()
	body, err := json.Marshal(k.body)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(wire.Request{Contract: 1, Features: []string{}, Op: k.op, Body: body}, "", "  ")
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it; -update writes
// them.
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

func decode(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	return v
}

// TestRecordedCases replays every case in testdata/cases: the answer is the committed one, a second run gives the same
// bytes, and a field the contract does not know changes nothing.
func TestRecordedCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req, err := os.ReadFile(filepath.Join(d, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(d, "response.json"))
			if err != nil {
				t.Fatal(err)
			}
			got := answer(t, req)
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes")
			}
			var env map[string]any
			if err := json.Unmarshal(req, &env); err != nil {
				t.Fatal(err)
			}
			env["unknown_extra"] = true
			if body, ok := env["body"].(map[string]any); ok {
				body["unknown_extra"] = true
			}
			extra, _ := json.Marshal(env)
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}

// TestPlantedFinding holds the planted report to one finding: its key, its path, its message with the package, version,
// ecosystem, ids and aliases, and the osv.dev page of the first id.
func TestPlantedFinding(t *testing.T) {
	resp, err := OSV{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(1, planted, "", false)), Fixtures: []string{"src/go.mod", "osv-db/osv-scalibr/Go/all.zip"}})
	if err != nil {
		t.Fatal(err)
	}
	want := wire.Finding{Key: "vulnerability", Path: "src/go.mod", Severity: wire.SeverityError, URL: "https://osv.dev/GO-2099-0002",
		Message: "example.test/lib 1.2.0 (Go) matches GO-2099-0002, CVE-2099-0002, GHSA-xxxx-xxxx-xxxx: An invented flaw in lib"}
	if !resp.Ran || len(resp.Findings) != 1 || resp.Findings[0] != want {
		t.Fatalf("got %+v, want one %+v", resp, want)
	}
}

// TestControlIsClean: a scan that finished with no advisory is ran, with no finding, and not an unrun scan.
func TestControlIsClean(t *testing.T) {
	for _, report := range []string{clean, `{"results": []}` + "\n"} {
		resp, err := OSV{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(0, report, "", false)), Fixtures: []string{"src/go.mod"}})
		if err != nil || !resp.Ran || len(resp.Findings) != 0 {
			t.Fatalf("got %+v, %v for %s", resp, err, report)
		}
	}
}

// TestAFailedRunIsNotClean: only exit 0 and 1 are a finished scan, even when stdout holds a report.
func TestAFailedRunIsNotClean(t *testing.T) {
	for _, exit := range []int{127, 128, 129, 130} {
		for _, report := range []string{clean, planted} {
			resp, err := OSV{}.Findings(wire.FindingsRequest{Gathered: gathered(nil, ran(exit, report, "", false)), Fixtures: []string{"src/go.mod"}})
			if err != nil || resp.Ran || len(resp.Findings) != 0 || !strings.Contains(resp.Why, "exited") {
				t.Fatalf("exit %d: got %+v, %v, want ran:false", exit, resp, err)
			}
		}
	}
}

// TestEntry holds the one entry: on, an error, its value the exemptions as the config writes them.
func TestEntry(t *testing.T) {
	resp, err := OSV{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf("osv-scanner.toml", own)}, ran(0, clean, "", false)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) != 1 {
		t.Fatalf("want one entry: %+v", resp)
	}
	e := resp.Entries[0]
	const value = `{"exemptions":[` +
		`{"kind":"ignoredVuln","id":"GO-2099-0001","reason":"an invented advisory, waiting on a fix","until":"2099-01-01T00:00:00Z"},` +
		`{"kind":"packageOverride","name":"example.test/lib","ecosystem":"Go","reason":"a test-only dependency","until":"2099-06-30"}]}`
	if e.Key != "vulnerability" || !e.On || e.Severity != wire.SeverityError || string(e.Value) != value {
		t.Fatalf("got %+v value %s", e, e.Value)
	}
}

// TestManifestDigest holds plugin.yaml's wasm to the plugin.wasm beside it (README.md of plugins/ gives the build).
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "wasm: sha256:" + hex.EncodeToString(sum[:])
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(man), "\n"+want+"\n") {
		t.Fatalf("plugin.yaml does not carry %q: rebuild plugin.wasm and write its digest", want)
	}
}

// TestRangeIsTheManifests holds the guard's range to the manifest's tool_versions and its program grant.
func TestRangeIsTheManifests(t *testing.T) {
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "tool_versions: \"" + toolVersions + "\"\n"; !strings.Contains(string(man), "\n"+want) {
		t.Errorf("plugin.yaml has no %q", want)
	}
	if !strings.Contains(string(man), "    versions: \""+toolVersions+"\"\n") {
		t.Errorf("the osv-scanner grant does not carry versions %q", toolVersions)
	}
}

// TestOutsideTheRange: a request for another tool version answers unsupported, for every operation.
func TestOutsideTheRange(t *testing.T) {
	for _, v := range []string{"2.7.0", "2.8.0", "3.0.0", "1.9.1"} {
		for _, op := range []string{"plan", "entries", "findings"} {
			body := `{"tool_version":"` + v + `","config":[],"have":[],"for":"config","target":"source","round":0,"fixtures":[]}`
			got := string(answer(t, []byte(`{"contract":1,"features":[],"op":"`+op+`","body":`+body+`}`)))
			if !strings.Contains(got, `"code":"unsupported"`) {
				t.Errorf("%s at %s: %s, want unsupported", op, v, got)
			}
		}
	}
}
