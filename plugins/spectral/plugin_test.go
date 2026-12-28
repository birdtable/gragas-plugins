package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "4.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

const own = `extends: spectral:oas
rules:
  info-contact: off
  operation-description: error
  info-license: true
  paths-kebab-case:
    message: a path is lower case
    severity: error
    given: $.paths[*]~
    then: {function: pattern, functionOptions: {match: "^[a-z0-9/{}-]+$"}}
`

// planted is the report of a run over a planted document; spectral counts lines and characters from 0.
const planted = `[{"code":"paths-kebab-case","path":["paths","/Users"],"message":"a path is lower case","severity":0,` +
	`"range":{"start":{"line":6,"character":2},"end":{"line":6,"character":8}},"source":"/scratch/planted.yaml"}]`

const warned = `[{"code":"info-description","path":["info"],"message":"planted","severity":1,` +
	`"range":{"start":{"line":1,"character":0},"end":{"line":1,"character":4}},"source":"/scratch/clean.yaml"}]`

const elsewhere = `[{"code":"oas3-schema","path":[],"message":"planted","severity":0,` +
	`"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":1}},"source":"/scratch/shared.yaml"}]`

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "6.17.1", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func ran(exit int, stdout, stderr string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

// second is r as the second step's result, after the guard's.
func second(r wire.Result) wire.Result {
	r.Step = 1
	return r
}

type kase struct {
	name, op string
	body     any
}

func cases() []kase {
	cfg := []wire.Config{conf(".spectral.yaml", own)}
	fx := []string{"planted.yaml", "clean.yaml"}
	pl := func(for_ wire.For, c []wire.Config, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(c), For: for_, Target: "api-spec", Fixtures: fixtures}
	}
	one := func(name, text string) []wire.Config { return []wire.Config{conf(name, text)} }
	found := func(r wire.Result) wire.FindingsRequest {
		r.Step = 1
		return wire.FindingsRequest{Gathered: gathered(cfg, asked(), r), Fixtures: fx}
	}
	entry := func(key string, off bool, value string) wire.PresetEntry {
		e := wire.PresetEntry{Key: key, Target: "api-spec", Off: off, Rules: []string{"r"}, Value: wire.Value(value)}
		if !off {
			e.Severity = wire.SeverityError
		}
		return e
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, cfg)},
		{"2-plan", "plan", pl(wire.ForRun, nil, fx...)},
		{"3-plan", "plan", pl(wire.ForConfig, one(".spectral.js", "export default {};\n"))},
		{"4-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: ./other.yaml\n"))},
		{"5-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: spectral:oas\nfunctions: [mine]\n"))},
		{"6-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: spectral:oas\nrules:\n  no-such-rule: error\n"))},
		{"7-plan", "plan", pl(wire.ForRun, cfg, "../outside.yaml")},
		{"8-plan", "plan", pl(wire.ForRun, cfg, "a(1).yaml")},
		{"9-plan", "plan", pl(wire.ForRun, cfg)},
		{"10-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, asked(), second(ran(0, "[]", ""))), Target: "api-spec"}},
		{"11-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, asked(), second(ran(2, "", "Error running Spectral!\n"))), Target: "api-spec"}},
		{"12-findings", "findings", found(ran(1, planted, ""))},
		{"13-findings", "findings", found(ran(0, "[]", ""))},
		{"14-findings", "findings", found(ran(0, warned, ""))},
		{"15-findings", "findings", found(ran(1, elsewhere, ""))},
		{"16-findings", "findings", found(ran(2, "", "No files found to lint.\n"))},
		{"17-build", "build", buildOf(entry("operation-description", false, ""), entry("info-contact", true, ""),
			entry("paths-kebab-case", false, `{"given":"$.paths[*]~","then":{"function":"pattern","functionOptions":{"match":"^[a-z0-9/{}-]+$"}}}`))},
		{"18-build", "build", buildOf(entry("nope", false, ""))},
		{"19-build", "build", buildOf(entry(parser, true, ""))},
		{"20-plan", "plan", pl(wire.ForConfig, one(".spectral.json", "{\"extends\": \"spectral:oas\", \"rules\": {\n# \"oas3-schema\": \"off\"\n}}\n"))},
		{"21-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: spectral:oas\nrules:\n  oas3-schema: error\n  <<: {oas3-schema: \"off\"}\n"))},
		{"22-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "rules:\n  mine:\n    given: $.info\n    then: {function: truthy}\n    severity: error\n    \"<<\": {severity: \"off\"}\n"))},
		{"23-plan", "plan", pl(wire.ForConfig, one(".spectral.json", "{\"extends\": \"spectral:oas\", \"rules\": {\"oas3-schema\": \"error\", \"oas3-schema\": \"off\"}}\n"))},
		{"24-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: spectral:oas\nrules:\n  oas3-schema: no\n"))},
		{"25-plan", "plan", pl(wire.ForConfig, one("api{v1}.spectral.yaml", own))},
		{"26-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "source"}},
		{"27-plan", "plan", pl(wire.ForConfig, one(".spectral.yaml", "extends: spectral:oas\n#\u2028rules: {info-license: error}\n"))},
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it; -update writes
// them, as the hosted record job does.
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

// served is the plugin's answer to one of the cases, by name.
func served(t *testing.T, name string) string {
	t.Helper()
	for _, k := range cases() {
		if k.name == name {
			return string(answer(t, envelope(t, k)))
		}
	}
	t.Fatalf("no case %s", name)
	return ""
}

// TestAnswers holds what each case answers: the planted violation, the clean run, the run that did not happen, and each
// refusal. Risk: a refused or failed run read as a clean one, or a position off by one.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"{scratch}/.spectral.yaml"`, probeName, `"sandboxed"`},
		"2-plan":      {`"{scratch}/planted.yaml"`, `"{scratch}/clean.yaml"`, `"place"`, `"--fail-on-unmatched-globs"`},
		"3-plan":      {`"refused"`, "YAML or JSON"},
		"4-plan":      {`"refused"`, "no other ruleset"},
		"5-plan":      {`"refused"`, "functions"},
		"6-plan":      {`"refused"`, "no-such-rule"},
		"7-plan":      {`"refused"`},
		"8-plan":      {`"refused"`, "pattern"},
		"9-plan":      {`"refused"`},
		"11-entries":  {"did not load the ruleset"},
		"12-findings": {`"ran":true`, `paths-kebab-case`, `"line":7`, `"column":3`, `"path":"planted.yaml"`, `"severity":"error"`},
		"13-findings": {`"ran":true`, `"findings":[]`},
		"14-findings": {`"ran":true`, `info-description`, `"severity":"warning"`},
		"15-findings": {`"ran":false`, "no fixture"},
		"16-findings": {`"ran":false`, "exited 2"},
		"17-build":    {`\"spectral:oas\",\n      \"off\"`, `\"info-contact\": \"off\"`, `\"operation-description\": \"error\"`, `\"paths-kebab-case\"`},
		"18-build":    {`"refused"`},
		"19-build":    {`"refused"`},
		"20-plan":     {`"refused"`, "not JSON"},
		"21-plan":     {`"refused"`, "merge key"},
		"22-plan":     {`"refused"`, "merge key"},
		"23-plan":     {`"refused"`, "twice"},
		"24-plan":     {`"refused"`, "no severity"},
		"25-plan":     {`"refused"`, "brace"},
		"26-plan":     {`"unsupported"`, "api-spec"},
		"27-plan":     {`"refused"`, "U+2028"},
	} {
		got := served(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s does not hold %s", name, got, w)
			}
		}
	}
}

func entries(t *testing.T, config string) map[string]wire.Entry {
	t.Helper()
	resp, err := Spectral{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf("spectral.yaml", config)}, asked(), second(ran(0, "[]", ""))), Target: "api-spec"})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]wire.Entry{}
	for _, e := range resp.Entries {
		out[e.Key] = e
	}
	return out
}

// TestEntries holds each rule on or off, at its severity, as the ruleset leaves it, under each way of extending.
func TestEntries(t *testing.T) {
	got := entries(t, own)
	for key, want := range map[string]wire.Severity{
		"info-contact": "", "operation-description": wire.SeverityError, "info-license": wire.SeverityWarning,
		"license-url": "", "path-params": wire.SeverityError, "paths-kebab-case": wire.SeverityError,
		parser: wire.SeverityError, unrecognized: wire.SeverityWarning,
	} {
		e, ok := got[key]
		if !ok || e.On != (want != "") || e.Severity != want {
			t.Errorf("%s: %+v (listed %v), want severity %q", key, e, ok, want)
		}
	}
	if !given(got["paths-kebab-case"].Value) || strings.Contains(string(got["paths-kebab-case"].Value), "severity") {
		t.Errorf("paths-kebab-case carries %s, want its definition without severity", got["paths-kebab-case"].Value)
	}
	if e := entries(t, "extends: [[spectral:oas, all]]\n")["license-url"]; !e.On {
		t.Error("all leaves license-url off")
	}
	if e := entries(t, "extends: [[spectral:oas, off]]\n")["path-params"]; e.On {
		t.Error("off leaves path-params on")
	}
}

// TestOneReading holds that a ruleset whose bytes the parsers of Spectral would read otherwise than the plugin is
// refused. Risk: a rule listed as on that the run of the project has off.
func TestOneReading(t *testing.T) {
	for name, c := range map[string]struct{ file, text, want string }{
		"a comment in JSON":           {"a.json", "{\n# \"a\": 1\n}", "not JSON"},
		"a trailing comma":            {"a.json", `{"extends": "spectral:oas",}`, "not JSON"},
		"a second JSON value":         {"a.json", `{"extends": "spectral:oas"} {}`, "not JSON"},
		"a JSON duplicate":            {"a.json", `{"rules": {}, "rules": {}}`, "twice"},
		"a JSON merge key":            {"a.json", `{"description": [{"<<": 1}]}`, "merge key"},
		"a prototype key":             {"a.json", `{"rules": {"__proto__": {}}}`, "__proto__"},
		"a YAML duplicate":            {"a.yaml", "rules: {}\nrules: {}\n", "twice"},
		"a nested merge key":          {"a.yaml", "description: [{<<: {}}]\n", "merge key"},
		"a key that is an alias":      {"a.yaml", "description: &k extends\n*k : spectral:oas\n", "string"},
		"a key that is no string":     {"a.yaml", "rules:\n  true: error\n", "string"},
		"a tag":                       {"a.yaml", "extends: !!str spectral:oas\n", "tag"},
		"a second document":           {"a.yaml", "extends: spectral:oas\n---\nrules: {}\n", "document"},
		"a next line character":       {"a.yaml", "extends: spectral:oas # \u0085rules: {}\n", "U+0085"},
		"a paragraph separator":       {"a.yaml", "extends: spectral:oas # \u2029rules: {}\n", "U+2029"},
		"not UTF-8":                   {"a.yaml", "\xff\xfee\x00", "UTF-8"},
		"the scalar 010":              {"a.yaml", "description: [010]\n", "quote it"},
		"the scalar -007":             {"a.yaml", "description: [-007]\n", "quote it"},
		"the scalar +5":               {"a.yaml", "description: [+5]\n", "quote it"},
		"the scalar 1_000":            {"a.yaml", "description: [1_000]\n", "quote it"},
		"the scalar 0b11":             {"a.yaml", "description: [0b11]\n", "quote it"},
		"the scalar -0x1":             {"a.yaml", "description: [-0x1]\n", "quote it"},
		"the scalar 0X1F":             {"a.yaml", "description: [0X1F]\n", "quote it"},
		"the scalar 0x1F":             {"a.yaml", "description: [0x1F]\n", "quote it"},
		"the scalar 0o7":              {"a.yaml", "description: [0o7]\n", "quote it"},
		"the scalar -0o7":             {"a.yaml", "description: [-0o7]\n", "quote it"},
		"the scalar 2024-01-01":       {"a.yaml", "description: [2024-01-01]\n", "quote it"},
		"the scalar .5":               {"a.yaml", "description: [.5]\n", "quote it"},
		"the scalar 1.":               {"a.yaml", "description: [1.]\n", "quote it"},
		"the scalar .inf":             {"a.yaml", "description: [.inf]\n", "quote it"},
		"the scalar 1e999":            {"a.yaml", "description: [1e999]\n", "quote it"},
		"the scalar 9007199254740993": {"a.yaml", "description: [9007199254740993]\n", "quote it"},
		"the scalar 2^53":             {"a.yaml", "description: [9007199254740992]\n", "quote it"},
		"a JSON number past 2^53":     {"a.json", `{"description": 9007199254740993}`, "2^53"},
	} {
		if _, err := readConfig([]wire.Config{conf(c.file, c.text)}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a refusal holding %s", name, err, c.want)
		}
	}
	if _, err := readConfig([]wire.Config{conf("a.json", `{"extends": "spectral:oas", "rules": {"oas3-schema": "off"}}`)}); err != nil {
		t.Errorf("a JSON ruleset: %v", err)
	}
	// JSON has one reader on both sides, which holds 2^53 as it is.
	if _, err := readConfig([]wire.Config{conf("a.json", `{"extends": "spectral:oas", "description": 9007199254740992}`)}); err != nil {
		t.Errorf("2^53 in JSON: %v", err)
	}
	plain := "description: [0, -12, 1.5, 2e3, 9007199254740991, '010', \"2024-01-01\", v1.2.3]\n"
	if _, err := readConfig([]wire.Config{conf("a.yaml", plain)}); err != nil {
		t.Errorf("decimals and quoted text: %v", err)
	}
	_, err := Spectral{}.Build(buildOf(wire.PresetEntry{Key: "mine", Severity: wire.SeverityError,
		Value: wire.Value(`{"given":"$.info","then":{"function":"truthy"},"<<":{"severity":"off"}}`)}))
	if err == nil || !strings.Contains(err.Error(), "merge key") {
		t.Errorf("build: %v, want a refusal naming the merge key", err)
	}
	// The preset reads what it wrote: a key of an entry's own, and a number rounded on the way, are refused.
	for name, c := range map[string]struct{ key, value, want string }{
		"a merge key as the entry": {"<<", `{"given":"$.info","then":{"function":"truthy"}}`, "merge key"},
		"a prototype as the entry": {"__proto__", `{"given":"$.info","then":{"function":"truthy"}}`, "__proto__"},
		"a number past 2^53":       {"mine", `{"given":"$.info","then":{"function":"length","functionOptions":{"max":9007199254740993}}}`, "BigInt"},
	} {
		_, err := Spectral{}.Build(buildOf(wire.PresetEntry{Key: c.key, Severity: wire.SeverityError, Value: wire.Value(c.value)}))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a refusal holding %s", name, err, c.want)
		}
	}
}

// TestFormat holds that unrecognized-format is on only when the ruleset holds a format, which alone makes Spectral
// report it, and that a plain off switches a rule off, as both parsers read it as the word.
func TestFormat(t *testing.T) {
	const declared = "rules:\n  mine: {given: $.info, then: {function: truthy}FORMATS}\n"
	for formats, on := range map[string]bool{"": false, ", formats: [oas3]": true} {
		text := strings.Replace(declared, "FORMATS", formats, 1)
		if e := entries(t, text)[unrecognized]; e.On != on || (e.Severity != "") != on {
			t.Errorf("%q: %+v, want on %v", text, e, on)
		}
	}
	if e := entries(t, "extends: [[spectral:oas, off]]\n")[unrecognized]; !e.On {
		t.Error("spectral:oas holds formats however it is extended")
	}
	if e := entries(t, "extends: spectral:oas\nrules:\n  oas3-schema: off\n")["oas3-schema"]; e.On {
		t.Error("a plain off leaves oas3-schema on")
	}
}

// TestReadBack holds that the ruleset the build writes reads back as the entries it was written from, and that every
// rule it leaves on beside them is one the manifest names.
func TestReadBack(t *testing.T) {
	var req wire.BuildRequest
	for _, k := range cases() {
		if k.name == "17-build" {
			req = k.body.(wire.BuildRequest)
		}
	}
	resp, err := Spectral{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	got := entries(t, resp.Files[0].Text)
	named := map[string]bool{}
	for _, b := range req.Packages[0].Entries {
		e := b.PresetEntry
		named[e.Key] = true
		g := got[e.Key]
		if g.On == e.Off || g.Severity != e.Severity {
			t.Errorf("%s: read back %+v, wrote %+v", e.Key, g, e)
		}
		if given(e.Value) {
			var a, b any
			if json.Unmarshal([]byte(e.Value), &a) != nil || json.Unmarshal([]byte(g.Value), &b) != nil || !reflect.DeepEqual(a, b) {
				t.Errorf("%s: read back the value %s, wrote %s", e.Key, g.Value, e.Value)
			}
		}
	}
	defaults := readbackDefaults(t)
	for key, e := range got {
		if e.On && !named[key] && !slices.Contains(defaults, key) {
			t.Errorf("%s reads back on, and the build does not name it and neither does the manifest", key)
		}
	}
}

func readbackDefaults(t *testing.T) []string {
	t.Helper()
	var m struct {
		Build struct {
			Readback struct{ Defaults []string }
		}
	}
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err == nil {
		err = json.Unmarshal(data, &m)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m.Build.Readback.Defaults
}

// TestManifest holds the manifest to the code: the version range, the build the op writes, the codes on by default,
// and every ruleset name spectral looks for, each of which can load code. The wasm digest is that of the plugin.wasm
// beside it.
func TestManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m["tool_versions"] != toolVersions {
		t.Errorf("tool_versions is %v, want %q", m["tool_versions"], toolVersions)
	}
	var names []any
	for _, dot := range []string{".", ""} {
		for _, ext := range []string{"yaml", "yml", "json", "js", "mjs"} {
			names = append(names, dot+"spectral."+ext)
		}
	}
	if !reflect.DeepEqual(m["code_configs"], names) || m["config_loads_code"] != true {
		t.Errorf("code_configs is %v, config_loads_code %v, want %v and true", m["code_configs"], m["config_loads_code"], names)
	}
	want := slices.Sorted(maps.Keys(always))
	if got := readbackDefaults(t); !slices.Equal(got, want) {
		t.Errorf("build.readback.defaults is %v, want %v", got, want)
	}
	if !reflect.DeepEqual(m["place"], []any{builtName}) {
		t.Errorf("place is %v, want %s", m["place"], builtName)
	}
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if want := "sha256:" + hex.EncodeToString(sum[:]); m["wasm"] != want {
		t.Errorf("plugin.json carries %v, not %q: rebuild plugin.wasm and write its digest", m["wasm"], want)
	}
}

// TestNoWeakening holds that a ruleset cannot weaken a rule while its entry still reads on: each way Spectral takes
// from a ruleset is refused. Risk: a rule that finds nothing, listed as on at error.
func TestNoWeakening(t *testing.T) {
	const ext = "extends: spectral:oas\n"
	for name, c := range map[string]struct{ text, want string }{
		"given and then over a rule": {ext + "rules:\n  path-params: {given: $.nothing, then: {function: truthy}}\n", "given"},
		"formats over a rule":        {ext + "rules:\n  path-params: {formats: [oas2]}\n", "formats"},
		"duplicate keys off":         {ext + "parserOptions: {duplicateKeys: off}\n", "duplicateKeys"},
		"incompatible values warn":   {ext + "parserOptions: {incompatibleValues: warn}\n", "incompatibleValues"},
		"another parser option":      {ext + "parserOptions: {other: error}\n", "other"},
		"parser options no mapping":  {ext + "parserOptions: off\n", "parserOptions"},
		"formats of the ruleset":     {ext + "formats: [oas2]\n", "formats"},
	} {
		if _, err := parse(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a refusal naming %s", name, err, c.want)
		}
	}
	for name, text := range map[string]string{
		"severity alone over a rule": ext + "rules:\n  path-params: {severity: warn}\n",
		"parser options at error":    ext + "parserOptions: {duplicateKeys: error, incompatibleValues: 0}\n",
	} {
		if _, err := parse(text); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestBuildAlias holds that the build refuses a declared rule's given that names an alias, in a string or a list: the
// entry's value does not hold what the alias points to.
func TestBuildAlias(t *testing.T) {
	for _, given := range []string{`"#Name"`, `["$.info","#Name"]`} {
		_, err := Spectral{}.Build(buildOf(wire.PresetEntry{Key: "mine", Severity: wire.SeverityError,
			Value: wire.Value(`{"given":` + given + `,"then":{"function":"truthy"}}`)}))
		if err == nil || !strings.Contains(err.Error(), "alias") {
			t.Errorf("given %s: %v, want a refusal naming the alias", given, err)
		}
	}
}

// TestCoreFunctions holds that a declared rule calls core functions only, in a ruleset that is read and in a build.
// Risk: a rule bound as on that Spectral cannot run, or one that runs a function of a file.
func TestCoreFunctions(t *testing.T) {
	for name, c := range map[string]struct {
		then string
		ok   bool
	}{
		"one core step":              {`{"function":"truthy"}`, true},
		"two core steps":             {`[{"function":"truthy"},{"field":"a","function":"xor"}]`, true},
		"a function of a file":       {`{"function":"mine"}`, false},
		"one of the two steps":       {`[{"function":"truthy"},{"function":"mine"}]`, false},
		"no function":                {`{"field":"a"}`, false},
		"a function that is no name": {`{"function":1}`, false},
		"no step":                    {`[]`, false},
	} {
		def := `{"given":"$.info","then":` + c.then + `}`
		_, read := parse(`{"rules":{"mine":` + def + `}}`)
		_, written := Spectral{}.Build(buildOf(wire.PresetEntry{Key: "mine", Severity: wire.SeverityError, Value: wire.Value(def)}))
		for op, err := range map[string]error{"read": read, "build": written} {
			if (err == nil) != c.ok {
				t.Errorf("%s, %s: %v, want accepted %v", name, op, err, c.ok)
			}
		}
	}
}

func buildOf(entries ...wire.PresetEntry) wire.BuildRequest {
	list := []wire.BuildEntry{}
	for _, e := range entries {
		list = append(list, wire.BuildEntry{PresetEntry: e, Files: []string{}, Exempt: []string{}})
	}
	return wire.BuildRequest{ToolVersion: "6.17.1", VersionFrom: "manifest", Mark: markGenerated, Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: list}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{},
		Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
}

// TestBuildLevels: a rule at warning is written at warn, one at report is switched off and shown, and what only a
// folder asks is named as not done.
func TestBuildLevels(t *testing.T) {
	req := buildOf(wire.PresetEntry{Key: "info-contact", Severity: wire.SeverityError, Rules: []string{"r"}})
	for level, want := range map[wire.RuleSetting]string{wire.SetWarn: `"info-contact": "warn"`, wire.SetReport: `"info-contact": "off"`} {
		req.Level = []wire.RuleLevel{{Rule: "r", Level: level}}
		resp, err := Spectral{}.Build(req)
		if err != nil || !strings.Contains(resp.Files[0].Text, want) || len(resp.NotDone) != 0 {
			t.Errorf("%s: %v %+v", level, err, resp)
		}
	}
	req.Level, req.LeftOut = nil, []wire.RuleLeftOut{{Rule: "r", Folders: []string{"web"}}}
	resp, err := Spectral{}.Build(req)
	if err != nil || !strings.Contains(resp.Files[0].Text, `"info-contact": "error"`) || len(resp.NotDone) != 1 {
		t.Errorf("left out in a folder: %v %+v", err, resp)
	}
}

// TestCompare: the project's own ruleset is weaker, covered, stricter or extra rule by rule, a ruleset of code is not
// read, and a rule the built file does not hold is missing.
func TestCompare(t *testing.T) {
	req := buildOf(wire.PresetEntry{Key: "info-contact", Severity: wire.SeverityWarning, Rules: []string{"r"}})
	built, err := Spectral{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	file := func(path, text string) []wire.File {
		return []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}
	}
	for _, c := range []struct {
		name, own, verdict string
		line               int
	}{
		{".spectral.yaml", "extends: spectral:oas\nrules:\n  info-contact: off\n", "weaker", 3},
		{".spectral.yaml", "rules:\n  info-contact: warn\nextends: spectral:oas\n", "covered", 2},
		{".spectral.json", `{"extends": "spectral:oas", "rules": {"info-contact": "error"}}`, "stricter", 1},
		{".spectral.yaml", "extends: spectral:oas\nrules:\n  info-license: error\n", "extra", 3},
		{".spectral.js", "export default {};\n", "", 0},
		{"spectral.yml", "extends: spectral:oas\nrules:\n  info-contact: off\n", "weaker", 3},
	} {
		resp, err := Spectral{}.Compare(wire.CompareRequest{Packages: req.Packages, Built: file(".gragas/presets/spectral/spectral.yaml", built.Files[0].Text), Own: file(c.name, c.own)})
		if err != nil {
			t.Fatal(err)
		}
		var verdict string
		var at int
		if len(resp.Lines) == 1 {
			verdict, at = string(resp.Lines[0].Verdict), resp.Lines[0].Line
		}
		if verdict != c.verdict || at != c.line || len(resp.Missing) != 0 || (len(resp.Unread) == 1) != (c.verdict == "") {
			t.Errorf("%s: %+v", c.own, resp)
		}
	}
	resp, err := Spectral{}.Compare(wire.CompareRequest{Packages: req.Packages})
	if err != nil || len(resp.Missing) != 1 {
		t.Errorf("nothing built: %v %+v", err, resp)
	}
}
