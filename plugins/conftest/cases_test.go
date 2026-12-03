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

const bundle = "1.0.1"

var update = flag.Bool("update", false, "write the testdata/cases that this file makes from the plugin's answers; a person reads the diff")

const tomlText = "policy = [\"policy\", \"extra/rules.rego\"]\nnamespace = [\"main\"]\n"

const wf = `package main

import rego.v1

# a comment: deny_not_a_rule contains msg if {
deny_no_latest contains msg if {
	input.image == "latest"
	msg := "image must not be latest"
}

warn_no_owner contains msg if {
	not input.owner
	msg := "owner should be set"
}

violation contains {"msg": "plain violation"} if input.bad

default deny_defaulted := false

deny_helper(x) := x
`

const other = "package other\n\ndeny contains msg if {\n\tmsg := \"other namespace\"\n}\n"
const unit = "package main\n\ndeny_in_test contains msg if {\n\tmsg := \"x\"\n}\n"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "0.71.1", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
}

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func read(round, step int, files ...wire.File) wire.Result {
	return wire.Result{Round: round, Step: step, Kind: wire.KindRead, Files: append([]wire.File{}, files...)}
}

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

type kase struct {
	name, op string
	body     any
}

func cases() []kase {
	pl := func(round int, for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "config", Round: round, Fixtures: fixtures}
	}
	policies := read(0, 0, file("policy/wf.rego", wf), file("policy/other.rego", other), file("policy/wf_test.rego", unit))
	cfg := []wire.Config{conf("conftest.toml", tomlText)}
	return []kase{
		{"1-plan", "plan", pl(0, wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(0, wire.ForConfig, gathered(nil))},
		{"3-plan", "plan", pl(1, wire.ForRun, gathered(cfg, policies), "fix/planted.json", "fix/clean.json")},
		{"4-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "policy = [\"../outside\"]\n")}))},
		{"5-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "update = [\"git::https://example.test/p.git\"]\n")}))},
		{"6-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{{Path: "conftest.toml"}}))},
		{"7-plan", "plan", pl(1, wire.ForConfig, gathered([]wire.Config{{Path: "conftest.toml"}}, read(0, 0, file("conftest.toml", "policy = \"rules\"\n"))))},
		{"8-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "policy = [\n")}))},
		{"9-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, policies), Target: "config"}},
		{"10-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Config{conf("conftest.toml", "all-namespaces = true\n")}, policies), Target: "config"}},
		{"11-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, read(0, 0)), Target: "config"}},
		{"13-plan", "plan", pl(1, wire.ForRun, gathered(cfg, policies), "../planted.json")},
		{"14-plan", "plan", pl(1, wire.ForRun, gathered(nil, read(0, 0, file("policy/wf.rego", wf))))},
		// Conftest folds a key's case, so these are data, update and all-namespaces to it.
		{"19-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "Data = [\"secrets.json\"]\n")}))},
		{"20-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "UPDATE = [\"git::https://example.test/p.git\"]\n")}))},
		{"21-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Config{conf("conftest.toml", "All-Namespaces = true\n")}, policies), Target: "config"}},
		{"22-plan", "plan", pl(0, wire.ForConfig, gathered([]wire.Config{conf("conftest.toml", "policy = \"policy\"\nPolicy = \"../outside\"\n")}))},
		// With no conftest.toml, Conftest would read a conftest.<ext> at the root for its config.
		{"23-plan", "plan", pl(1, wire.ForRun, gathered(nil, read(0, 0, file("policy/wf.rego", wf))), "conftest.json")},
		{"24-plan", "plan", pl(1, wire.ForRun, gathered([]wire.Config{conf("Conftest.yaml", "data: [secrets.json]\n")}, read(0, 0, file("policy/wf.rego", wf))), "fix/planted.json")},
		// A case-insensitive file system folds ſ (U+017F) to s, so 25's fixture is conftest.json to it. With conftest.toml
		// named by --config-file, another root config file is not read, so 26 runs.
		{"25-plan", "plan", pl(1, wire.ForRun, gathered(nil, read(0, 0, file("policy/wf.rego", wf))), "fix/planted.json", "confteſt.json")},
		{"26-plan", "plan", pl(1, wire.ForRun, gathered([]wire.Config{conf("conftest.toml", tomlText), conf("conftest.JSON", "{}")}, policies), "fix/planted.json")},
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it; -update writes them.
// The recorded cases (the findings, made by `gragas plugin record`) are held by TestRecordedCases.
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
				for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
					if err := os.WriteFile(filepath.Join(dir, f), b, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				return
			}
			for f, b := range map[string][]byte{"request.json": req, "response.json": pretty.Bytes()} {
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

// TestRecordedCases replays every case in testdata/cases, those made by -update and those `gragas plugin record` made: the
// answer is the committed one, a second run gives the same bytes, and a field the contract does not know changes nothing.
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
	want := "tool_versions: \"" + toolVersions + "\"\n"
	if !strings.Contains(string(man), "\n"+want) {
		t.Errorf("plugin.yaml has no %q", want)
	}
	if !strings.Contains(string(man), "    versions: \""+toolVersions+"\"\n") {
		t.Errorf("the conftest grant does not carry versions %q", toolVersions)
	}
}

// TestOutsideTheRange: a request for another tool version answers unsupported, for every operation.
func TestOutsideTheRange(t *testing.T) {
	for _, v := range []string{"0.71.0", "0.72.0", "1.0.0"} {
		for _, op := range []string{"plan", "entries", "findings"} {
			body := `{"tool_version":"` + v + `","config":[],"have":[],"for":"config","target":"config","round":0,"fixtures":[]}`
			got := string(answer(t, []byte(`{"contract":1,"features":[],"op":"`+op+`","body":`+body+`}`)))
			if !strings.Contains(got, `"code":"unsupported"`) {
				t.Errorf("%s at %s: %s, want unsupported", op, v, got)
			}
		}
	}
}

// TestRegoRules holds the reader of rule heads to what it must find and what it must not.
func TestRegoRules(t *testing.T) {
	pkg, rules := regoRules(wf)
	if pkg != "main" {
		t.Fatalf("package %q", pkg)
	}
	var got []string
	for _, r := range rules {
		got = append(got, r.name+":"+string(r.severity))
	}
	want := []string{"deny_no_latest:error", "warn_no_owner:warning", "violation:error"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rules %v, want %v", got, want)
	}
	if pkg, rules := regoRules("deny contains x if true\n"); pkg != "" || len(rules) != 1 {
		t.Errorf("a file with no package: %q, %v", pkg, rules)
	}
	if _, rules := regoRules("package a.b\r\nwarn[msg] {\r\n msg := 1\r\n}\r\n"); len(rules) != 1 || rules[0].name != "warn" {
		t.Errorf("v0 head with CRLF: %v", rules)
	}
}
