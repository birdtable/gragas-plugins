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
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "3.0.1"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

type kase struct {
	name, op string
	body     any
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	// Numbered as the plugin's own steps: the first result is round 0, what follows it are the steps of round 1.
	numbered := append([]wire.Result{}, have...)
	for i := 1; i < len(numbered); i++ {
		numbered[i].Round, numbered[i].Step = 1, i-1
	}
	return wire.Gathered{ToolVersion: "18.2.0", Scratch: "/scratch", Config: config, Have: numbered}
}

func conf(name, text string) []wire.Config {
	return []wire.Config{{Path: name, Data: &wire.Bytes{Data: []byte(text)}}}
}

func ran(exit int, stdout, report, stderr string) wire.Result {
	cut := false
	r := wire.Result{Kind: wire.KindRun, Exit: &exit, Cut: &cut, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Files: []wire.File{}}
	if report != "" {
		r.Files = []wire.File{{Path: reportName, Data: wire.Bytes{Data: []byte(report)}}}
	}
	return r
}

const (
	rc      = `{"rules":{"color-no-hex":true}}`
	sheet   = "a.css"
	printdd = `{"rules":{"block-no-empty":null,"color-no-hex":[true],"declaration-property-value-disallowed-list":[{"outline":["none"]},{"severity":"warning","message":"m"}]}}`
	// printedPreset is what Stylelint 18.2.0 prints of the file 31-preset writes, and named is its report of a sheet with the planted lines, the source path replaced.
	printedPreset = `{"reportDescriptionlessDisables":[true,{"severity":"error"}],"rules":{"block-no-empty":null,"color-no-hex":[true,{"severity":"error"}],"declaration-property-value-allowed-list":[{"z-index":["1"]},{"message":"Not allowed \"%s: %s\" [r.1/stacking: z-index]","severity":"warning"}],"declaration-property-value-disallowed-list":[{"/color$/":["red"],"margin":["/^-/"]},{"message":"Disallowed \"%s: %s\" [r.1/named-color: /color$/; r.1/negative: margin]","severity":"error"}],"length-zero-no-unit":[true,{"ignore":["custom-properties"],"severity":"warning"}]}}`
	named         = `[{"source":"/scratch/a.css","deprecations":[],"invalidOptionWarnings":[],"parseErrors":[],"errored":true,"warnings":[{"line":2,"column":33,"endLine":2,"endColumn":34,"rule":"declaration-property-value-allowed-list","severity":"warning","text":"Not allowed \"z-index: 9\" [r.1/stacking: z-index] (declaration-property-value-allowed-list)"},{"line":1,"column":13,"endLine":1,"endColumn":17,"rule":"declaration-property-value-disallowed-list","severity":"error","text":"Disallowed \"margin: -1px\" [r.1/named-color: /color$/; r.1/negative: margin] (declaration-property-value-disallowed-list)"},{"line":2,"column":19,"endLine":2,"endColumn":22,"rule":"declaration-property-value-disallowed-list","severity":"error","text":"Disallowed \"border-color: red\" [r.1/named-color: /color$/; r.1/negative: margin] (declaration-property-value-disallowed-list)"},{"line":3,"column":1,"endLine":3,"endColumn":23,"rule":"--report-descriptionless-disables","severity":"error","text":"Disable for \"all\" is missing a description"}]}]`
	planted       = `[{"source":"/scratch/a.css","invalidOptionWarnings":[],"warnings":[{"line":2,"column":10,"rule":"color-no-hex","severity":"error","text":"t"}]}]`
	unparsed      = `[{"source":"/scratch/a.css","invalidOptionWarnings":[],"parseErrors":[{"line":1,"column":1,"rule":"selector-max-id","severity":"error","text":"Cannot parse selector (parseError)","stylelintType":"parseError"}],"warnings":[]}]`
	// boundPrint has every entry rulebook 4c990e4d binds to Stylelint, in the form of a print. It is written by hand, not
	// recorded from Stylelint.
	boundPrint = `{"rules":{` +
		`"annotation-no-unknown":[true,{"severity":"error"}],` +
		`"at-charset-rule-no-invalid":[true,{"severity":"error"}],` +
		`"at-rule-descriptor-no-unknown":[true,{"severity":"error"}],` +
		`"at-rule-descriptor-value-no-unknown":[true,{"severity":"error"}],` +
		`"at-rule-no-deprecated":[true,{"severity":"error"}],` +
		`"block-no-empty":[true,{"severity":"error"}],` +
		`"color-named":["never",{"severity":"error"}],` +
		`"color-no-hex":[true,{"severity":"error"}],` +
		`"comment-no-empty":[true,{"severity":"error"}],` +
		`"custom-property-no-missing-var-function":[true,{"severity":"error"}],` +
		`"declaration-block-no-duplicate-custom-properties":[true,{"severity":"error"}],` +
		`"declaration-block-no-duplicate-properties":[true,{"severity":"error"}],` +
		`"declaration-block-no-shorthand-property-overrides":[true,{"severity":"error"}],` +
		`"declaration-no-important":[true,{"severity":"error"}],` +
		`"declaration-property-unit-disallowed-list":[{"/^margin/":["px","rem","em","pt","pc","cm","mm","in","ex","ch","lh","rlh","vw","vh","vmin","vmax"],"/^padding/":["px","rem","em","pt","pc","cm","mm","in","ex","ch","lh","rlh","vw","vh","vmin","vmax"],"/gap$/":["px","rem","em","pt","pc","cm","mm","in","ex","ch","lh","rlh","vw","vh","vmin","vmax"],"/radius$/":["px","rem","em","pt","pc","cm","mm","in","ex","ch","lh","rlh","vw","vh","vmin","vmax"],"font-size":["px","rem","em","pt","pc","cm","mm","in","ex","ch","lh","rlh","vw","vh","vmin","vmax"]},{"severity":"error"}],` +
		`"declaration-property-value-allowed-list":[{"box-shadow":["none","/^var\\(--[\\w-]+\\)(\\s*,\\s*var\\(--[\\w-]+\\))*$/"]},{"severity":"error"}],` +
		`"declaration-property-value-disallowed-list":[{"height":["/100vh/"],"max-height":["/100vh/"],"min-height":["/100vh/"]},{"severity":"error"}],` +
		`"declaration-property-value-keyword-no-deprecated":[true,{"severity":"error"}],` +
		`"font-family-no-duplicate-names":[true,{"severity":"error"}],` +
		`"font-family-no-missing-generic-family-keyword":[true,{"severity":"error"}],` +
		`"function-calc-no-unspaced-operator":[true,{"severity":"error"}],` +
		`"function-disallowed-list":[["rgb","rgba","hsl","hsla","hwb","lab","lch","oklab","oklch","color","color-mix"],{"severity":"error"}],` +
		`"keyframe-block-no-duplicate-selectors":[true,{"severity":"error"}],` +
		`"keyframe-declaration-no-important":[true,{"severity":"error"}],` +
		`"media-feature-name-no-unknown":[true,{"severity":"error"}],` +
		`"media-feature-name-value-no-unknown":[true,{"severity":"error"}],` +
		`"media-query-no-invalid":[true,{"severity":"error"}],` +
		`"media-type-no-deprecated":[true,{"severity":"error"}],` +
		`"named-grid-areas-no-invalid":[true,{"severity":"error"}],` +
		`"nesting-selector-no-missing-scoping-root":[true,{"severity":"error"}],` +
		`"no-descending-specificity":[true,{"severity":"error"}],` +
		`"no-duplicate-at-import-rules":[true,{"severity":"error"}],` +
		`"no-duplicate-selectors":[true,{"severity":"error"}],` +
		`"no-empty-source":[true,{"severity":"error"}],` +
		`"no-invalid-double-slash-comments":[true,{"severity":"error"}],` +
		`"no-invalid-position-at-import-rule":[true,{"severity":"error"}],` +
		`"no-invalid-position-declaration":[true,{"severity":"error"}],` +
		`"no-irregular-whitespace":[true,{"severity":"error"}],` +
		`"property-disallowed-list":[["margin-left","margin-right","padding-left","padding-right","border-left","border-right","left","right"],{"severity":"error"}],` +
		`"property-no-deprecated":[true,{"severity":"error"}],` +
		`"property-no-unknown":[true,{"severity":"error"}],` +
		`"selector-anb-no-unmatchable":[true,{"severity":"error"}],` +
		`"selector-no-deprecated":[true,{"severity":"error"}],` +
		`"selector-no-invalid":[true,{"severity":"error"}],` +
		`"selector-no-unmatchable":[true,{"severity":"error"}],` +
		`"selector-pseudo-class-no-unknown":[true,{"severity":"error"}],` +
		`"selector-pseudo-element-no-unknown":[true,{"severity":"error"}],` +
		`"syntax-string-no-invalid":[true,{"severity":"error"}],` +
		`"value-no-invalid":[true,{"severity":"error"}]}}`
	control = `[{"source":"/scratch/a.css","invalidOptionWarnings":[],"warnings":[]}]`
)

// second is a plan asked for round 1, after the print.
func second(req wire.PlanRequest) wire.PlanRequest {
	req.Round = 1
	return req
}

func cases() []kase {
	cfg := conf(".stylelintrc.json", rc)
	// A config with a function in it, and what the wrapper prints of it.
	jsFunction := conf("stylelint.config.mjs", `export default {rules: {"color-no-hex": [true, {message: () => "m"}]}};`)
	const unheld = `{"rules":{},"gragasUnprintable":["rules.color-no-hex.1.message"]}`
	pl := func(for_ wire.For, g wire.Gathered, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: for_, Target: "source", Fixtures: fixtures}
	}
	fd := func(have wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, ran(0, `{"rules":{}}`, "", ""), have), Fixtures: []string{sheet}}
	}
	entry := func(key string, severity wire.Severity, off bool, value, options string) wire.PresetEntry {
		e := wire.PresetEntry{Key: key, Target: "source", Severity: severity, Off: off, Rules: []string{"r.1"}}
		if value != "" {
			e.Value = wire.Value(value)
		}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForRun, gathered(cfg), sheet)},
		{"3-plan", "plan", pl(wire.ForRun, gathered(nil), sheet)},
		{"4-plan", "plan", pl(wire.ForRun, gathered(cfg), "a{b}.css")},
		{"5-plan", "plan", second(pl(wire.ForRun, gathered(cfg, ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")), sheet))},
		{"6-plan", "plan", second(pl(wire.ForRun, gathered(jsFunction, ran(0, unheld, "", "")), sheet))},
		{"7-plan", "plan", pl(wire.ForConfig, gathered(conf(presetName, `import rules from "./rules.mjs"; export default { rules };`)))},
		{"26-findings", "findings", wire.FindingsRequest{Gathered: gathered(jsFunction, ran(0, unheld, "", "")), Fixtures: []string{sheet}}},
		// The first entries case of the version by name is what a preset golden is read back with, so it is the print of
		// 31-preset.
		{"11-entries", "entries", wire.EntriesRequest{Gathered: gathered(conf(presetName, "export default {};\n"), ran(0, printedPreset, "", "")), Target: "source"}},
		{"12-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(78, "", "", "bad config")), Target: "source"}},
		{"13-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, printdd, "", "")), Target: "source"}},
		{"14-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, boundPrint, "", "")), Target: "source"}},
		{"21-findings", "findings", fd(ran(2, "", planted, ""))},
		{"22-findings", "findings", fd(ran(0, "", control, ""))},
		{"23-findings", "findings", fd(ran(78, "", "", "bad config"))},
		{"24-findings", "findings", fd(ran(2, "", named, ""))},
		{"25-findings", "findings", fd(ran(2, "", unparsed, ""))},
		{"31-preset", "preset", wire.PresetRequest{ToolVersion: "18.2.0", Mark: "Generated by gragas from the rulebook.", Inputs: []wire.File{}, Entries: []wire.PresetEntry{
			entry("color-no-hex", wire.SeverityError, false, `true`, ""),
			entry("block-no-empty", "", true, "", ""),
			entry("length-zero-no-unit", wire.SeverityWarning, false, `true`, `{"ignore":["custom-properties"]}`),
			entry("declaration-property-value-disallowed-list:negative", wire.SeverityError, false, `{"margin":["/^-/"]}`, ""),
			entry("declaration-property-value-disallowed-list:named-color", wire.SeverityError, false, `{"/color$/":["red"]}`, ""),
			entry("declaration-property-value-allowed-list:stacking", wire.SeverityWarning, false, `{"z-index":["1"]}`, ""),
			entry("reportDescriptionlessDisables", wire.SeverityError, false, "", ""),
		}}},
		{"32-preset", "preset", wire.PresetRequest{ToolVersion: "18.2.0", Mark: "Generated by gragas from the rulebook.", Inputs: []wire.File{}, Entries: []wire.PresetEntry{
			entry("declaration-property-value-disallowed-list:one", wire.SeverityError, false, `{"margin":["/^-/"]}`, ""),
			entry("declaration-property-value-disallowed-list:two", wire.SeverityError, false, `{"margin":["0"]}`, ""),
		}}},
		{"33-preset-proto", "preset", wire.PresetRequest{ToolVersion: "18.2.0", Inputs: []wire.File{}, Entries: []wire.PresetEntry{
			entry("color-no-hex", wire.SeverityError, false, `true`, `{"__proto__":{"severity":"warning"}}`),
		}}},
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
	b, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestManifestDigest holds plugin.json's wasm to the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "sha256:" + hex.EncodeToString(sum[:])
	if got := manifest(t)["wasm"]; got != want {
		t.Fatalf("plugin.json carries %v, not %q: rebuild plugin.wasm and write its digest", got, want)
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
		t.Fatalf("plugin.json carries %v and %v, want %q", m["tool_versions"], g["versions"], toolVersions)
	}
}
