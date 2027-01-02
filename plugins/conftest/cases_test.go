package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/contract"
	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "5.0.0"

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
		// An entry whose options the built policy is read back with, by the plugin test of the engine.
		{"27-build", "build", wire.BuildRequest{ToolVersion: "0.71.1", VersionFrom: "manifest", Mark: "made", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{Exempt: []string{}, Files: []string{"**/*.yml"}, PresetEntry: wire.PresetEntry{
				Key: "pinned", Target: "config", Severity: wire.SeverityError, Rules: []string{"r.1"},
				Options: wire.Value(`{"rego":"package gragas.pinned\n\nimport rego.v1\n\ndeny contains msg if {\n\tinput.image == \"latest\"\n\tmsg := \"pin it\"\n}\n","today":false}`),
			}}}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}},
		// A policy with no rule would check nothing, so its options are refused.
		{"28-build", "build", wire.BuildRequest{ToolVersion: "0.71.1", VersionFrom: "manifest", Mark: "made", Inputs: []wire.File{}, Places: map[string]wire.Value{},
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{Exempt: []string{}, Files: []string{"**/*.yml"}, PresetEntry: wire.PresetEntry{
				Key: "pinned", Target: "config", Severity: wire.SeverityError, Rules: []string{"r.1"},
				Options: wire.Value(`{"rego":"package gragas.pinned\n"}`),
			}}}}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}},
	}
}

func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	return plugintest.Answer(t, New, request)
}

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it; -update writes them.
// The recorded cases (the findings, made by `gragas plugin record`) are held by TestRecordedCases.
func TestCases(t *testing.T) {
	var all []plugintest.Case
	for _, k := range cases() {
		all = append(all, plugintest.Case{Name: k.name, Op: wire.Op(k.op), Body: k.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}

// TestRecordedCases replays every case in testdata/cases, those made by -update and those `gragas plugin record` made: the
// answer is the committed one, a second run gives the same bytes, and a field the contract does not know changes nothing.
func TestRecordedCases(t *testing.T) {
	plugintest.Replay(t, New, filepath.Join(bundle, "testdata", "cases"), *update)
}

// TestNothingElseChangesAnAnswer: a second run gives the same bytes, and so does a
// request with a field the plugin does not know.
func TestNothingElseChangesAnAnswer(t *testing.T) {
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
			got := answer(t, req)
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes\n first: %s\nsecond: %s", got, again)
			}
			var env map[string]any
			if err := json.Unmarshal(req, &env); err != nil {
				t.Fatal(err)
			}
			env["unknown_extra"] = true
			if body, ok := env["body"].(map[string]any); ok {
				body["unknown_extra"] = true
			}
			extra, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}

// manifest is the plugin.json of the bundle, read as JSON.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("plugin.json is not JSON: %v", err)
	}
	return m
}

// TestManifestDigest holds plugin.json's wasm to the plugin.wasm beside it (README.md of plugins/ gives the build).
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if got, want := manifest(t)["wasm"], "sha256:"+hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("plugin.json carries wasm %v, want %q: rebuild plugin.wasm and write its digest", got, want)
	}
}

// TestManifestAnswers holds what the manifest answers for conftest: build writes the rulebook's policies, and gragas
// places them with the config and capabilities file the run line names.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	if m["contract"] != float64(4) || m["kind"] != "tool" || m["name"] != "conftest" || m["version"] != bundle {
		t.Errorf("plugin.json is not conftest %s of contract 4: %v %v %v %v", bundle, m["contract"], m["kind"], m["name"], m["version"])
	}
	// true: the .rego files the tool loads are code.
	if m["config_loads_code"] != true {
		t.Errorf("plugin.json config_loads_code is %v, want true", m["config_loads_code"])
	}
	want := map[string]any{
		"delivery": "place", "extends": false,
		"place":    []any{builtConfig, builtCapabilities, builtScript},
		"setting":  map[string]any{"file": builtScript, "argv": []any{"{file}"}},
		"build":    map[string]any{"names": []any{"*.rego", builtConfig, builtCapabilities, builtScript, shownName}, "inputs": []any{}, "mark": true},
		"provides": []any{"plan", "entries", "findings", "build", "compare"},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("%s %v, want %v", key, m[key], w)
		}
	}
	// An example of two files, a list beside today.json, is a folder: gragas runs one for a plugin that says so.
	if want := []any{"pair-trees"}; m["pair_trees"] != true || !reflect.DeepEqual(m["needs"], want) {
		t.Errorf("pair_trees %v, needs %v: want true and %v", m["pair_trees"], m["needs"], want)
	}
	if want := []any{"config"}; !reflect.DeepEqual(m["targets"], want) {
		t.Errorf("targets %v, want %v", m["targets"], want)
	}
	// gragas holds a reader of conftest too: unless the two name the same files and both read the project's, check
	// drops the tool's rules.
	if want := map[string]any{"files": []any{configFile}, "project": true}; !reflect.DeepEqual(m["config"], want) {
		t.Errorf("config %v, want %v", m["config"], want)
	}
}

// TestTheRunLineIsTheProofsRun holds the manifest's run line to the script build writes, and the script's words up to
// "--" to the run a proof makes, but for where the files lie and what only changes the print.
func TestTheRunLineIsTheProofsRun(t *testing.T) {
	wiring, _ := manifest(t)["wiring"].(map[string]any)
	line, _ := wiring["run_line"].(string)
	if want := "sh " + presetsDir + "/" + builtScript; line != want {
		t.Fatalf("run_line %q, want %q", line, want)
	}
	// gragas takes a run line only where it holds the setting's words as they stand (check_project_ci_tools.go).
	setting, _ := manifest(t)["setting"].(map[string]any)
	argv, _ := setting["argv"].([]any)
	words := make([]string, 0, len(argv))
	for _, w := range argv {
		words = append(words, strings.ReplaceAll(fmt.Sprint(w), "{file}", presetsDir+"/"+fmt.Sprint(setting["file"])))
	}
	if filled := strings.Join(words, " "); filled == "" || !strings.Contains(" "+line+" ", " "+filled+" ") {
		t.Errorf("run_line does not hold the setting's words %q", filled)
	}
	_, exec, ok := strings.Cut(script("", []scripted{{name: "a", patterns: []string{"a.yml"}}}), "\nexec conftest ")
	flags, files, cut := strings.Cut(exec, " -- ")
	if !ok || !cut || files != "\"$@\"\n" {
		t.Fatalf("the script ends %q", exec)
	}
	placed := map[string]string{
		presetsDir + "/" + builtConfig:       "{scratch}/" + placedConfig,
		presetsDir + "/" + builtCapabilities: "{scratch}/" + placedCapabilities,
		presetsDir + "/a.rego":               "{scratch}/" + presetsDir + "/a.rego",
	}
	got := strings.Fields(flags)
	for i, w := range got {
		if to, ok := placed[w]; ok {
			got[i] = to
		}
	}
	steps, err := rulebookSteps([]built{{name: "a", path: presetsDir + "/a.rego"}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	proof := steps[0].Run.Argv
	printing := []string{"--suppress-exceptions=false", "--quiet=false", "--output", "json", "--no-color", "--"}
	want := slices.DeleteFunc(slices.Clone(proof), func(w string) bool { return slices.Contains(printing, w) })
	if !slices.Equal(got, want) {
		t.Errorf("script %v\n proof %v", got, want)
	}
}

// TestRangeIsTheManifests holds the guard's range to the manifest's tool_versions and its program grant.
func TestRangeIsTheManifests(t *testing.T) {
	m := manifest(t)
	if m["tool_versions"] != toolVersions {
		t.Errorf("plugin.json has tool_versions %v, want %q", m["tool_versions"], toolVersions)
	}
	programs, _ := m["programs"].([]any)
	if len(programs) != 1 {
		t.Fatalf("plugin.json grants %d programs, want the one conftest", len(programs))
	}
	if grant, _ := programs[0].(map[string]any); grant["id"] != "conftest" || grant["versions"] != toolVersions {
		t.Errorf("the conftest grant is %v, want versions %q", programs[0], toolVersions)
	}
}

// TestOutsideTheRange: a request for another tool version answers unsupported, for every operation.
func TestOutsideTheRange(t *testing.T) {
	for _, v := range []string{"0.71.0", "0.72.0", "1.0.0"} {
		for _, op := range []string{"plan", "entries", "findings"} {
			body := `{"tool_version":"` + v + `","config":[],"have":[],"for":"config","target":"config","round":0,"fixtures":[]}`
			got := string(answer(t, []byte(`{"contract":`+strconv.Itoa(contract.Version)+`,"features":[],"op":"`+op+`","body":`+body+`}`)))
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
