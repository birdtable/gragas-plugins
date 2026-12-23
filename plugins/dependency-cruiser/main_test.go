package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "3.1.1"

var update = flag.Bool("update", false, "write each case's response.json from the plugin's answer; a person reads the diff")

// answer is what the plugin says to one request: the same ServeIO the wasm module runs on its stdin and stdout.
func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	plugin.ServeIO(bytes.NewReader(request), &out, p)
	return out.Bytes()
}

func decode(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	return v
}

// TestCases replays each testdata case: the response is the one committed, a second run gives the same bytes, and a
// field the contract does not know in the request changes nothing.
func TestCases(t *testing.T) {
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
			if *update {
				if err := os.WriteFile(filepath.Join(d, "response.json"), got, 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(filepath.Join(d, "response.json"))
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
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
			extra, _ := json.Marshal(env)
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}

// caseAnswer is the plugin's answer to one case's request, decoded; TestCases holds it to the committed response.
func caseAnswer(t *testing.T, name string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", name, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, _ := decode(t, answer(t, b)).(map[string]any)
	return m
}

// TestTheKeyIsTheRuleName: the planted pair (a cycle and an import of a missing file) gives one finding of each rule,
// keyed by the rule's name, the rulebook's key form for the tool, with the rule's severity; the clean pair gives none, and
// a config the tool refuses is a run that did not happen.
func TestTheKeyIsTheRuleName(t *testing.T) {
	planted, _ := caseAnswer(t, "8-findings")["ok"].(map[string]any)
	b, _ := json.Marshal(planted)
	const want = `{"findings":[{"key":"no-circular","message":"no-circular","path":"bad/a.js","severity":"error"},{"key":"not-to-unresolvable","message":"not-to-unresolvable","path":"bad/b.js","severity":"warning"}],"ran":true}`
	if string(b) != want {
		t.Errorf("planted\n%s\nwant\n%s", b, want)
	}
	clean, _ := caseAnswer(t, "9-findings")["ok"].(map[string]any)
	if f, _ := clean["findings"].([]any); len(f) != 0 || clean["ran"] != true {
		t.Errorf("clean: %v, want a run with no finding", clean)
	}
	failed, _ := caseAnswer(t, "10-findings")["ok"].(map[string]any)
	if failed["ran"] != false || failed["why"] == nil {
		t.Errorf("refused config: %v, want a run that did not happen, with why", failed)
	}
}

// TestTheEntriesAreTheRuleSetUsed: the config read gives each forbidden rule the report says it used, its to the value
// and its from the options; the rule of severity ignore is not in the report, so it is no entry.
func TestTheEntriesAreTheRuleSetUsed(t *testing.T) {
	ok, _ := caseAnswer(t, "2-entries")["ok"].(map[string]any)
	entries, _ := ok["entries"].([]any)
	var keys []string
	for _, e := range entries {
		m, _ := e.(map[string]any)
		keys = append(keys, m["key"].(string)+":"+m["severity"].(string))
		if m["options"] == nil || m["value"] == nil {
			t.Errorf("entry %v has no options or no value", m["key"])
		}
	}
	if got, want := strings.Join(keys, " "), "no-circular:error no-deprecated-core:info not-to-unresolvable:warning"; got != want {
		t.Errorf("entries %s, want %s", got, want)
	}
	got, _ := json.Marshal(entries)
	const want = `[{"key":"no-circular","on":true,"options":{"path":"."},"severity":"error","value":{"circular":true}},{"key":"no-deprecated-core","on":true,"options":{"path":"."},"severity":"info","value":{"dependencyTypes":["core"],"path":"^punycode$"}},{"key":"not-to-unresolvable","on":true,"options":{"path":"."},"severity":"warning","value":{"couldNotResolve":true}}]`
	if string(got) != want {
		t.Errorf("entries\n%s\nwant\n%s", got, want)
	}
}

// TestThePresetReadsBack is check C23 in Go: case 1-entries is the config of case 11-preset, the file the preset
// writes, and its have the tool's run over it at 18.9.0; the entries read back are the preset's entries that are not
// trial, with their value, options and severity, and the trial entry is on as well, at warning.
func TestThePresetReadsBack(t *testing.T) {
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "1-entries", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Body struct {
			Config []struct {
				Data struct{ Text string }
			}
		}
	}
	if err := json.Unmarshal(b, &req); err != nil {
		t.Fatal(err)
	}
	preset, _ := caseAnswer(t, "11-preset")["ok"].(map[string]any)
	files, _ := preset["files"].([]any)
	if len(files) != 1 || len(req.Body.Config) != 1 || files[0].(map[string]any)["text"] != req.Body.Config[0].Data.Text {
		t.Fatalf("case 1-entries does not hold the file case 11-preset writes: record it again from the preset")
	}
	ok, _ := caseAnswer(t, "1-entries")["ok"].(map[string]any)
	got, _ := json.Marshal(ok["entries"])
	const want = `[{"key":"no-circular","on":true,"options":{"path":"^src"},"severity":"error","value":{"circular":true}},{"key":"not-to-unresolvable","on":true,"options":{"path":"."},"severity":"warning","value":{"couldNotResolve":true}}]`
	if string(got) != want {
		t.Errorf("read back\n%s\nwant\n%s", got, want)
	}
}

func planRequest(config ...wire.Config) wire.PlanRequest {
	return wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "18.9.0", Config: config, Have: []wire.Result{}},
		For: wire.ForConfig, Target: "source", Round: 0}
}

func cfg(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

// TestAConfigThatReachesBeyondItsFileIsRefused: an extends, an import or a require of a relative or absolute path is
// refused at the config's data; an extends of a package is not.
func TestAConfigThatReachesBeyondItsFileIsRefused(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []wire.Config{
		cfg(".dependency-cruiser.json", `{"extends": "./base.json", "forbidden": []}`),
		cfg(".dependency-cruiser.json", `{"extends": ["dependency-cruiser/configs/recommended", "/etc/base.json"]}`),
		cfg(".dependency-cruiser.js", "module.exports = { extends: '../shared.js' };\n"),
		cfg(".dependency-cruiser.cjs", "const r = require('./rules.cjs');\nmodule.exports = { forbidden: r };\n"),
		cfg(".dependency-cruiser.mjs", "import r from \"../rules.mjs\";\nexport default { forbidden: r };\n"),
	} {
		_, err := p.Plan(planRequest(c))
		var refused *wire.Error
		if !errors.As(err, &refused) || refused.Path != "/config/0/data/text" {
			t.Errorf("%s %q: %v, want a refusal at /config/0/data/text", c.Path, c.Data.Text(), err)
		}
	}
	if _, err := p.Plan(planRequest(cfg(".dependency-cruiser.js", "module.exports = { extends: 'dependency-cruiser/configs/recommended-strict' };\n"))); err != nil {
		t.Errorf("an extends of a package: %v, want a plan", err)
	}
}

// TestAPresetRuleWithNoFromIsRefused: a binding with no options, or with empty ones, has no from, which
// dependency-cruiser refuses; the refusal names the entry's options.
func TestAPresetRuleWithNoFromIsRefused(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range []json.RawMessage{nil, json.RawMessage(`{}`), json.RawMessage(`null`)} {
		_, err := p.Preset(wire.PresetRequest{ToolVersion: "18.9.0", Mark: "m", Inputs: []wire.File{}, Entries: []wire.PresetEntry{
			{Key: "no-circular", Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(`{"circular":true}`), Options: o, Rules: []string{"r.1"}}}})
		var refused *wire.Error
		if !errors.As(err, &refused) || refused.Path != "/entries/0/options" {
			t.Errorf("options %s: %v, want a refusal at /entries/0/options", o, err)
		}
	}
}

// manifest is the manifest.json of the bundle, read as JSON.
func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("manifest.json is not JSON: %v", err)
	}
	return m
}

// TestToolVersionsAgree holds the range in main.go to the adapter's and the manifest's.
func TestToolVersionsAgree(t *testing.T) {
	var a struct {
		ToolVersions string `yaml:"tool_versions"`
	}
	if err := yaml.Unmarshal(adapter, &a); err != nil {
		t.Fatal(err)
	}
	m := manifest(t)
	programs, _ := m["programs"].([]any)
	if len(programs) != 1 {
		t.Fatalf("manifest.json grants %d programs, want the one dependency-cruiser", len(programs))
	}
	grant, _ := programs[0].(map[string]any)
	for what, v := range map[string]any{"adapter.yaml": a.ToolVersions, "manifest.json": m["tool_versions"], "manifest.json's program": grant["versions"]} {
		if v != toolVersions {
			t.Errorf("%s names %q, main.go %q", what, v, toolVersions)
		}
	}
}

// TestManifestAnswers holds what the manifest answers for dependency-cruiser: it extends the installed package's
// preset, says where the installed build and its version are, and installs the one package at one exact release.
// Risk: a bundle whose wiring names another file, leaving the project's config extending nothing.
func TestManifestAnswers(t *testing.T) {
	m := manifest(t)
	if m["contract"] != float64(3) || m["kind"] != "tool" || m["name"] != "dependency-cruiser" || m["version"] != bundle {
		t.Errorf("manifest.json is not dependency-cruiser "+bundle+" of contract 3: %v %v %v %v", m["contract"], m["kind"], m["name"], m["version"])
	}
	if needs, _ := m["needs"].([]any); m["pair_trees"] != true || !slices.Contains(needs, any("pair-trees")) {
		t.Errorf("an example of two modules is a folder: pair_trees %v, needs %v", m["pair_trees"], m["needs"])
	}
	if m["delivery"] != "extend" || m["extends"] != true {
		t.Errorf("dependency-cruiser extends the installed build: delivery %v, extends %v", m["delivery"], m["extends"])
	}
	if _, placed := m["place"]; placed {
		t.Errorf("dependency-cruiser places nothing, and manifest.json holds place")
	}
	wiring, _ := m["wiring"].(map[string]any)
	wantImport := map[string]any{"at": "/extends", "form": "list", "target": "{build}/presets/dependency-cruiser/.dependency-cruiser.json"}
	if !reflect.DeepEqual(wiring["import"], wantImport) {
		t.Errorf("the import is %v, want %v", wiring["import"], wantImport)
	}
	wantInstall := []any{"npm", "install", "--save-dev", "--save-exact", "dependency-cruiser@18.9.0"}
	if !reflect.DeepEqual(wiring["install"], wantInstall) {
		t.Errorf("the install line is %v, want %v", wiring["install"], wantInstall)
	}
	wantLocate := map[string]any{"manifest": "package.json", "name": "/name", "version": "/version"}
	if !reflect.DeepEqual(m["locate"], wantLocate) {
		t.Errorf("the locator is %v, want %v", m["locate"], wantLocate)
	}
}

// TestManifestDigest: the manifest's wasm digest is the one of the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if got, want := manifest(t)["wasm"], "sha256:"+hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("manifest.json carries wasm %v, want %q: rebuild plugin.wasm (see plugins/README.md) and write its digest", got, want)
	}
}

// TestPresetGolden: the preset answer of case 11-preset, written as gragas prints a preset, is byte for byte the golden.
// gragas has no dependency-cruiser preset of its own to take one from, so the golden is this plugin's, read by a person
// when it changes: the mark on line 1, the trial rule at warn, and each rule's from, to and severity.
func TestPresetGolden(t *testing.T) {
	req, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "11-preset", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
			Notes []string
		}
	}
	if err := json.Unmarshal(answer(t, req), &resp); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, f := range resp.Ok.Files {
		got.WriteString("=== " + f.Path + " (dependency-cruiser, copy-once false)\n" + f.Text)
	}
	for _, n := range resp.Ok.Notes {
		got.WriteString("note: " + n + "\n")
	}
	golden := filepath.Join(bundle, "testdata", "golden", "preset.golden")
	if *update {
		if err := os.MkdirAll(filepath.Dir(golden), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, []byte(got.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Fatalf("the preset differs from the golden\n got: %q\nwant: %q", got.String(), want)
	}
}

// TestManifestField: the manifest sets config_loads_code to true. A manifest without the member, and one that says
// false, must each fail the check.
func TestManifestField(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	declares := func(m map[string]any) bool { return m["config_loads_code"] == true }
	if !declares(m) {
		t.Fatalf("manifest.json does not declare config_loads_code: true")
	}
	m["config_loads_code"] = false
	if declares(m) {
		t.Fatalf("the check passes a manifest that declares config_loads_code: false")
	}
	delete(m, "config_loads_code")
	if declares(m) {
		t.Fatalf("the check passes a manifest that does not declare config_loads_code")
	}
}
