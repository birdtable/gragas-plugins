package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "3.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

const head = "openapi: 3.0.3\ninfo: {title: t, version: \"1\"}\n"

const (
	baseDoc = head + "paths:\n  /a:\n    get:\n      responses:\n        \"200\": {description: ok}\n"
	revDoc  = head + "paths:\n  /b:\n    get:\n      responses:\n        \"200\": {description: ok}\n"
	both    = baseDoc + "---\n" + revDoc
)

const own = "response-optional-property-removed err\nrequest-parameter-became-required none\n"

// planted is a report of a run over the two documents: one change oasdiff places in the revision, one in the base.
const planted = `[{"id":"request-parameter-became-required","text":"the request parameter became required","level":3,` +
	`"revisionSource":{"file":"/scratch/oasdiff-revision.yaml","line":4,"column":5}},` +
	`{"id":"api-path-removed-without-deprecation","text":"API path removed without deprecation","level":2,` +
	`"baseSource":{"file":"/scratch/oasdiff-base.yaml","line":4,"column":3}}]`

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "1.45.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func ran(exit int, stdout, stderr string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Round: 1, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

func read(path, text string) wire.Result {
	return wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}}
}

type kase struct {
	name, op string
	body     any
}

func planAt(round int, for_ wire.For, c []wire.Config, have []wire.Result, fixtures ...string) wire.PlanRequest {
	return wire.PlanRequest{Gathered: gathered(c, have...), For: for_, Target: "api-spec", Round: round, Fixtures: fixtures}
}

// second is the second round of a run over text.
func second(text string) wire.PlanRequest {
	return planAt(1, wire.ForRun, nil, []wire.Result{read("api.yaml", text)}, "api.yaml")
}

func found(text string, runs ...wire.Result) wire.FindingsRequest {
	return wire.FindingsRequest{Gathered: gathered(nil, append([]wire.Result{read("api.yaml", text)}, runs...)...), Fixtures: []string{"api.yaml"}}
}

// ruleList is what `oasdiff checks changelog -f json` prints, as far as the plugin reads it: rules.go's own, less the
// ids of drop, with the ids of level at that level.
func ruleList(drop string, level map[string]string) string {
	var out []map[string]string
	for _, l := range []struct {
		level string
		ids   []string
	}{{"error", errorRules}, {"warning", warnRules}, {"info", infoRules}} {
		for _, id := range l.ids {
			if id == drop {
				continue
			}
			at := l.level
			if v, ok := level[id]; ok {
				at = v
				delete(level, id)
			}
			out = append(out, map[string]string{"id": id, "level": at})
		}
	}
	for id, at := range level {
		out = append(out, map[string]string{"id": id, "level": at})
	}
	b, _ := json.Marshal(out)
	return string(b)
}

// listed is the config round as gathered: the load check, then the tool's list of rules.
func listed(c []wire.Config, list string) wire.EntriesRequest {
	return wire.EntriesRequest{Gathered: gathered(c, ran(0, "[]", ""), ran(0, list, "")), Target: "api-spec"}
}

func cases() []kase {
	cfg := []wire.Config{conf(presetName, own)}
	one := func(path, text string) wire.PlanRequest {
		return planAt(0, wire.ForConfig, []wire.Config{conf(path, text)}, nil)
	}
	preset := func(entries ...wire.PresetEntry) wire.PresetRequest {
		return wire.PresetRequest{ToolVersion: "1.45.0", Inputs: []wire.File{}, Entries: append([]wire.PresetEntry{}, entries...)}
	}
	entry := func(key string, sev wire.Severity) wire.PresetEntry {
		return wire.PresetEntry{Key: key, Target: "api-spec", Off: sev == "", Severity: sev, Rules: []string{"r"}}
	}
	ext := head + "paths:\n  /a:\n    get:\n      responses:\n        \"200\": {$ref: \"other.yaml#/X\"}\n"
	return []kase{
		{"1-plan", "plan", planAt(0, wire.ForConfig, cfg, nil)},
		{"2-plan", "plan", planAt(0, wire.ForRun, cfg, nil, "api.yaml")},
		{"3-plan", "plan", second(both)},
		{"4-plan", "plan", second("--- # base\n" + both)},
		{"5-plan", "plan", second(baseDoc)},
		{"6-plan", "plan", second(both + "---\n" + revDoc)},
		{"7-plan", "plan", second(baseDoc + "---\n" + head + "paths: {}\n")},
		{"8-plan", "plan", one(".oasdiff.yaml", "err-ignore: ignore.txt\n")},
		{"9-plan", "plan", one(".oasdiff.toml", "")},
		{"10-plan", "plan", one(presetName, "no-such-rule err\n")},
		{"11-plan", "plan", one(presetName, "# a comment\n")},
		{"12-plan", "plan", planAt(0, wire.ForRun, cfg, nil, "../outside.yaml")},
		{"13-plan", "plan", planAt(0, wire.ForRun, cfg, nil, "a.yaml", "b.yaml")},
		{"14-plan", "plan", planAt(0, wire.ForRun, cfg, nil, "a[1].yaml")},
		{"15-entries", "entries", listed(cfg, ruleList("", nil))},
		{"16-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(104, "", "Error: x\n"), ran(0, ruleList("", nil), "")), Target: "api-spec"}},
		{"17-findings", "findings", found(both, ran(0, planted, ""))},
		{"18-findings", "findings", found(both, ran(0, "[]", ""))},
		{"19-findings", "findings", found(both, ran(123, "", "Error: failed to load revision spec: encountered disallowed external reference: \"other.yaml#/X\"\n"))},
		{"20-findings", "findings", found(head + "paths: {}\n---\n" + revDoc)},
		{"21-findings", "findings", found(baseDoc + "---\ninfo: {}\npaths: {/a: {}}\n")},
		{"22-findings", "findings", found(baseDoc + "---\n" + ext, ran(123, "", "Error: encountered disallowed external reference\n"))},
		{"23-preset", "preset", preset(entry("response-optional-property-removed", wire.SeverityError), entry("api-path-removed-without-deprecation", ""))},
		{"24-preset", "preset", preset(entry("nope", wire.SeverityError))},
		{"28-entries", "entries", listed(cfg, ruleList("endpoint-added", nil))},
		{"29-entries", "entries", listed(cfg, ruleList("", map[string]string{"a-new-rule": "error"}))},
		{"30-entries", "entries", listed(cfg, ruleList("", map[string]string{"endpoint-added": "warning"}))},
		{"31-findings", "findings", found(baseDoc + "---\n" + head + "paths: {/a: {}}\n")},
		{"32-preset", "preset", preset(entry("endpoint-added", wire.SeverityError), entry("endpoint-added", wire.SeverityWarning))},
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

// TestCases serves each request this file makes and holds the plugin's answer to the response beside it.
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

// TestAnswers holds what each case answers. Risk: a comparison of nothing, or of a part, read as a clean one.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"argv":["checks","changelog"`, `"--severity-levels","{scratch}/oasdiff-severity-levels.txt"`, `"--allow-external-refs=false"`},
		"2-plan":      {`"glob":"api.yaml"`, `"final":false`},
		"3-plan":      {`"{scratch}/oasdiff-base.yaml","{scratch}/oasdiff-revision.yaml"`, `"--config"`, `"--allow-external-refs=false"`},
		"4-plan":      {`"{scratch}/oasdiff-base.yaml"`},
		"5-plan":      {`"refused"`, "holds 1"},
		"6-plan":      {`"refused"`, "holds 3"},
		"7-plan":      {`"steps":[]`, `"final":true`},
		"8-plan":      {`"refused"`, "err-ignore"},
		"9-plan":      {`"refused"`},
		"10-plan":     {`"refused"`, "no-such-rule"},
		"11-plan":     {`"refused"`},
		"12-plan":     {`"refused"`},
		"13-plan":     {`"refused"`},
		"14-plan":     {`"refused"`},
		"16-entries":  {"did not load"},
		"17-findings": {`"ran":true`, `"line":12`, `"column":5`, `"path":"api.yaml"`, `"severity":"warning"`},
		"18-findings": {`"ran":true`, `"findings":[]`},
		"19-findings": {`"ran":false`, "external reference"},
		"20-findings": {`"ran":false`, "base"},
		"21-findings": {`"ran":false`, "revision"},
		"22-findings": {`"ran":false`, "external reference"},
		"23-preset":   {`response-optional-property-removed err\n`, `api-path-removed-without-deprecation none\n`, `request-parameter-became-required none\n`},
		"24-preset":   {`"refused"`},
		"28-entries":  {"did not load", "endpoint-added"},
		"29-entries":  {"did not load", "a-new-rule"},
		"30-entries":  {"did not load", "endpoint-added"},
		"31-findings": {`"ran":false`, "revision"},
		"32-preset":   {`endpoint-added err\n`},
	} {
		got := served(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %.600s does not hold %s", name, got, w)
			}
		}
	}
	// The change placed in the base has no line: a line of the placed copy is no line of the example.
	if got := served(t, "17-findings"); strings.Count(got, `"line":`) != 1 {
		t.Errorf("17-findings: %s holds a line for a change placed in the base", got)
	}
}

// TestEntries holds each rule on or off as the severity levels file leaves it.
func TestEntries(t *testing.T) {
	resp, err := Oasdiff{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(presetName, own)}, ran(0, "[]", ""), ran(0, ruleList("", nil), "")), Target: "api-spec"})
	if err != nil {
		t.Fatal(err)
	}
	if want := len(errorRules) + len(warnRules) + len(infoRules); len(resp.Entries) != want {
		t.Fatalf("%d entries, want %d", len(resp.Entries), want)
	}
	on := map[string]wire.Entry{}
	for _, e := range resp.Entries {
		on[e.Key] = e
	}
	for key, want := range map[string]wire.Severity{
		"response-optional-property-removed":   wire.SeverityError,
		"request-parameter-became-required":    "",
		"api-path-removed-without-deprecation": wire.SeverityError,
		"endpoint-added":                       "",
	} {
		if e := on[key]; e.On != (want != "") || e.Severity != want {
			t.Errorf("%s: %+v, want severity %q", key, e, want)
		}
	}
}

func TestToolVersionsMatchTheManifest(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Versions string `json:"tool_versions"`
	}
	if err := json.Unmarshal(b, &m); err != nil || m.Versions != toolVersions {
		t.Fatalf("the manifest holds %q (%v), the plugin %q", m.Versions, err, toolVersions)
	}
}

// TestManifestDigest holds manifest.json's wasm to the plugin.wasm beside it (README.md of plugins/ gives the build).
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "sha256:" + hex.EncodeToString(sum[:])
	var m struct {
		Wasm string `json:"wasm"`
	}
	if err := json.Unmarshal(b, &m); err != nil || m.Wasm != want {
		t.Fatalf("manifest.json carries %q (%v), not %q: rebuild plugin.wasm and write its digest", m.Wasm, err, want)
	}
}

// TestSplit holds which lines cut a file. Risk: the wrong two texts compared.
func TestSplit(t *testing.T) {
	for text, want := range map[string][]document{
		"a\n---\nb\n":              {{"a\n", 0}, {"b\n", 2}},
		"---\na\n--- # next\nb":    {{"a\n", 1}, {"b", 3}},
		"---#\na\r\n---\t#x\r\nb": {{"---#\na\r\n", 0}, {"b", 3}},
		"a\n ---\n----\n--- x\n":   {{"a\n ---\n----\n--- x\n", 0}},
	} {
		if got := split(text); !slices.Equal(got, want) {
			t.Errorf("split(%q) = %v, want %v", text, got, want)
		}
	}
}

// TestRecordedRules replays the entries case the real tool's recording writes: its list of rules is rules.go's, ids
// and levels, or the plugin answers no entries. The preset switches off only what rules.go names.
func TestRecordedRules(t *testing.T) {
	req, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "25-entries", "request.json"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("case 25 of testdata/record.json is not recorded yet")
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := answer(t, req); !bytes.HasPrefix(got, []byte(`{"ok":{"entries":`)) {
		t.Fatalf("the recorded round answers %.600s", got)
	}
}

// TestNoFileIsPlacedTwice holds that a plan's steps place no file where one is: the engine has each config in the
// scratch folder already, the steps of a round share that folder, and it refuses a step that places a file over one.
func TestNoFileIsPlacedTwice(t *testing.T) {
	cfg := []wire.Config{conf(presetName, own)}
	for name, req := range map[string]wire.PlanRequest{
		"config": planAt(0, wire.ForConfig, cfg, nil),
		"run":    planAt(1, wire.ForRun, cfg, []wire.Result{read("api.yaml", both)}, "api.yaml"),
	} {
		resp, err := Oasdiff{}.Plan(req)
		if err != nil || len(resp.Steps) == 0 {
			t.Fatalf("%s: %d steps, %v", name, len(resp.Steps), err)
		}
		there := map[string]bool{presetName: true}
		for i, step := range resp.Steps {
			if step.Run == nil {
				continue
			}
			for _, f := range step.Run.Place {
				if there[f.Path] {
					t.Errorf("%s: step %d places %s where a file is", name, i, f.Path)
				}
				there[f.Path] = true
			}
		}
	}
}
