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

const own = "enable=avoid-nullary-conditions,check-unassigned-uppercase\ndisable=SC2086,SC3000-SC4000 # a range\ndisable=SC2244\n"

// planted is the report of a run over a planted script, its two comments out of the contract's order.
const planted = `{"comments":[{"file":"/scratch/planted.sh","line":3,"endLine":3,"column":6,"endColumn":8,"level":"info",` +
	`"code":2086,"message":"planted","fix":null},{"file":"/scratch/planted.sh","line":2,"endLine":2,"column":1,` +
	`"endColumn":4,"level":"style","code":2006,"message":"old form","fix":null}]}
`

const elsewhere = `{"comments":[{"file":"/scratch/.shellcheckrc","line":1,"endLine":1,"column":1,"endColumn":1,` +
	`"level":"error","code":1134,"message":"Failed to process","fix":null}]}
`

const clean = `{"comments":[]}
`

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "0.12.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func ran(exit int, stdout, stderr string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

type kase struct {
	name, op string
	body     any
}

func cases() []kase {
	cfg := []wire.Config{conf(".shellcheckrc", own)}
	fx := []string{"planted.sh", "clean.sh"}
	pl := func(for_ wire.For, c []wire.Config, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(c), For: for_, Target: "source", Fixtures: fixtures}
	}
	one := func(text string) []wire.Config { return []wire.Config{conf(".shellcheckrc", text)} }
	found := func(r wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, r), Fixtures: fx}
	}
	preset := func(entries ...wire.PresetEntry) wire.PresetRequest {
		return wire.PresetRequest{ToolVersion: "0.12.0", Mark: markGenerated, Inputs: []wire.File{}, Entries: append([]wire.PresetEntry{}, entries...)}
	}
	entry := func(key string, off bool) wire.PresetEntry {
		e := wire.PresetEntry{Key: key, Target: "source", Off: off, Rules: []string{"r"}}
		if !off {
			e.Severity = wire.SeverityInfo
		}
		return e
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, cfg)},
		{"2-plan", "plan", pl(wire.ForRun, nil, fx...)},
		{"3-plan", "plan", pl(wire.ForConfig, one("enable=no-such-check\n"))},
		{"4-plan", "plan", pl(wire.ForConfig, one("external-sources=true\n"))},
		{"5-plan", "plan", pl(wire.ForConfig, one("extended-analysis=false\n"))},
		{"6-plan", "plan", pl(wire.ForConfig, one("disable=SC1, SC2\n"))},
		{"7-plan", "plan", pl(wire.ForRun, cfg, "../outside.sh")},
		{"8-plan", "plan", pl(wire.ForRun, cfg, "sub/.editorconfig")},
		{"9-plan", "plan", pl(wire.ForRun, cfg)},
		{"10-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, clean, "")), Target: "source"}},
		{"11-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(4, "", "Unrecognized option\n")), Target: "source"}},
		{"12-findings", "findings", found(ran(1, planted, ""))},
		{"13-findings", "findings", found(ran(0, clean, ""))},
		{"14-findings", "findings", found(ran(1, elsewhere, ""))},
		{"15-findings", "findings", found(ran(2, clean, "/scratch/gone.sh: openBinaryFile: does not exist\n"))},
		{"16-preset", "preset", preset(entry("SC2244", false), entry(uppercase, false), entry("SC2086", true), entry("SC2006", false))},
		{"17-preset", "preset", preset(entry("SC9999", false))},
		{"18-plan", "plan", pl(wire.ForConfig, one("source=x\tenable=all\n"))},
		{"19-plan", "plan", pl(wire.ForConfig, one("shell=bash\r\n"))},
		{"20-plan", "plan", pl(wire.ForConfig, one("source-path=a\rb\n"))},
		{"21-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(1, elsewhere, "")), Target: "source"}},
		{"22-plan", "plan", pl(wire.ForConfig, []wire.Config{conf("sub/.editorconfig", own)})},
		{"23-plan", "plan", pl(wire.ForConfig, one("disable=SC+2086\n"))},
		{"24-plan", "plan", pl(wire.ForConfig, []wire.Config{conf(".shellcheckrc", own), conf("sub/.shellcheckrc", own)})},
		{"25-plan", "plan", pl(wire.ForConfig, []wire.Config{conf(".editorconfig", own)})},
		{"26-plan", "plan", pl(wire.ForConfig, []wire.Config{{Path: ".shellcheckrc"}})},
		{"27-plan", "plan", pl(wire.ForConfig, one("no-such-key=1\n"))},
		{"28-plan", "plan", pl(wire.ForConfig, one("extended-analysis=local\n"))},
		{"29-plan", "plan", pl(wire.ForConfig, one("extended-analysis=none\n"))},
		{"30-findings", "findings", found(cutShort(ran(1, planted, "")))},
		{"31-findings", "findings", found(ran(1, strings.Replace(planted, `"level":"style"`, `"level":"fatal"`, 1), ""))},
		{"32-plan", "plan", pl(wire.ForConfig, one("source=\n"))},
		{"33-plan", "plan", pl(wire.ForConfig, one("source-path= enable=all\n"))},
		{"34-plan", "plan", pl(wire.ForConfig, one("shell=\"\"\n"))},
	}
}

// cutShort is a run whose report the engine cut.
func cutShort(r wire.Result) wire.Result {
	cut := true
	r.Cut = &cut
	return r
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

// TestAnswers holds what each case answers: the planted findings in order, the clean run, the run that did not happen,
// and each refusal. Risk: a refused or failed run read as a clean one.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"{scratch}/.shellcheckrc"`, `"{null}"`, `".editorconfig"`},
		"2-plan":      {`"{scratch}/planted.sh"`, `"{scratch}/clean.sh"`, `"--rcfile"`},
		"3-plan":      {`"refused"`, "no-such-check"},
		"4-plan":      {`"refused"`, "external-sources"},
		"5-plan":      {`"refused"`, "extended-analysis"},
		"6-plan":      {`"refused"`, "key=value"},
		"7-plan":      {`"refused"`},
		"8-plan":      {`"refused"`, "reads as config"},
		"9-plan":      {`"refused"`},
		"11-entries":  {"did not load the config"},
		"13-findings": {`"ran":true`, `"findings":[]`},
		"14-findings": {`"ran":false`, "SC1134"},
		"15-findings": {`"ran":false`, "exited 2"},
		"16-preset":   {`enable=avoid-nullary-conditions,check-unassigned-uppercase\ndisable=SC2086,SC2243\n`},
		"17-preset":   {`"refused"`},
		"18-plan":     {`"refused"`, "tab or CR"},
		"19-plan":     {`"refused"`, "tab or CR"},
		"20-plan":     {`"refused"`, "tab or CR"},
		"21-entries":  {"did not take the config", "SC1134"},
		"22-plan":     {`"refused"`, "is not one"},
		"23-plan":     {`"refused"`, "no code"},
		"24-plan":     {`"refused"`, "a second"},
		"25-plan":     {`"refused"`, "is not one"},
		"26-plan":     {`"refused"`, "no bytes"},
		"27-plan":     {`"refused"`, "no directive"},
		"28-plan":     {`"refused"`, "less than the entries say"},
		"29-plan":     {`"refused"`, "less than the entries say"},
		"30-findings": {`"ran":false`, "cut short"},
		"31-findings": {`"ran":false`, "does not know"},
		"32-plan":     {`"refused"`, "source has no value"},
		"33-plan":     {`"refused"`, "source-path has no value"},
		"34-plan":     {`"refused"`, "shell has no value"},
	} {
		got := served(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s does not hold %s", name, got, w)
			}
		}
	}
	got := served(t, "12-findings")
	first, second := strings.Index(got, "SC2006"), strings.Index(got, "SC2086")
	if !strings.Contains(got, `"ran":true`) || first < 0 || second < first {
		t.Errorf("12-findings: %s does not hold SC2006 then SC2086", got)
	}
}

func entries(t *testing.T, config string) map[string]wire.Entry {
	t.Helper()
	resp, err := ShellCheck{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".shellcheckrc", config)}, ran(0, clean, "")), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]wire.Entry{}
	for _, e := range resp.Entries {
		if _, twice := got[e.Key]; twice {
			t.Fatalf("%s twice", e.Key)
		}
		got[e.Key] = e
	}
	return got
}

// TestEntries holds each entry on or off as the config leaves it: a disabled code and a range are off, a range's upper
// code is not in it, and an optional check's code is on only when the check is enabled.
func TestEntries(t *testing.T) {
	got := entries(t, own)
	for key, want := range map[string]bool{"SC2006": true, "SC2086": false, "SC3010": false, "SC2243": true,
		"SC2244": false, "SC2248": false, uppercase: true} {
		if e, ok := got[key]; !ok || e.On != want {
			t.Errorf("%s: on %v (listed %v), want %v", key, e.On, ok, want)
		}
	}
	if e := entries(t, "disable=SC2000-SC2002\n"); e["SC2000"].On || e["SC2001"].On {
		t.Error("the codes of the range are on")
	}
	if e := entries(t, "enable=all\ndisable=SC2000-SC2002\n"); !e["SC2002"].On || !e["SC2248"].On {
		t.Error("a code past the range, or of a check enable=all names, is off")
	}
	if e := entries(t, "disable=SC2086\tenable=add-default-case\n"); e["SC2086"].On || !e["SC2249"].On {
		t.Error("a tab-separated line is not read as its two directives")
	}
	if got := entries(t, "disable=all\n")["SC1000"]; got.On {
		t.Error("disable=all leaves a code on")
	}
}

// TestPresetReadBack reads the preset's own file back: every entry it was written from is on or off as asked, and no
// entry that is off by default comes on unasked.
func TestPresetReadBack(t *testing.T) {
	asked := map[string]bool{"SC2244": true, "SC2086": false, uppercase: true}
	var in []wire.PresetEntry
	for key, on := range asked {
		in = append(in, wire.PresetEntry{Key: key, Target: "source", Off: !on, Rules: []string{"r"}})
	}
	resp, err := ShellCheck{}.Preset(wire.PresetRequest{ToolVersion: "0.12.0", Inputs: []wire.File{}, Entries: in})
	if err != nil {
		t.Fatal(err)
	}
	plain := entries(t, "")
	for key, e := range entries(t, resp.Files[0].Text) {
		want, named := asked[key]
		if !named {
			want = plain[key].On
		}
		if e.On != want {
			t.Errorf("%s: on %v, want %v (%s)", key, e.On, want, resp.Files[0].Text)
		}
	}
}

// TestManifest holds the manifest to the code: the version range, the defaults the read-back takes, and no config file
// run as code. The wasm digest is that of the plugin.wasm beside it.
func TestManifest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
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
	if got, ok := m["code_configs"].([]any); !ok || len(got) != 0 {
		t.Errorf("code_configs is %v, want an empty list", m["code_configs"])
	}
	if got := m["config_loads_code"]; got != false {
		t.Errorf("config_loads_code is %v, want false", got)
	}
	var want []string
	for _, c := range defaultCodes {
		want = append(want, c.key())
	}
	slices.Sort(want)
	if n := len(slices.Compact(slices.Clone(want))); n != len(want) {
		t.Errorf("the code table holds %d codes twice", len(want)-n)
	}
	var got struct {
		Preset struct {
			Readback struct{ Defaults []string }
		}
	}
	if err := json.Unmarshal(data, &got); err != nil || !slices.Equal(got.Preset.Readback.Defaults, want) {
		t.Errorf("preset.readback.defaults is not the codes on by default (%v)", err)
	}
	if !reflect.DeepEqual(m["place"], []any{presetName}) {
		t.Errorf("place is %v, want %s", m["place"], presetName)
	}
	// The engine refuses a placed name that starts or ends with a dot.
	if strings.HasPrefix(presetName, ".") || strings.HasSuffix(presetName, ".") {
		t.Errorf("the placed preset is %s, a name the engine refuses", presetName)
	}
	preset, _ := m["preset"].(map[string]any)
	setting, _ := m["setting"].(map[string]any)
	if preset["path"] != presetName || setting["file"] != presetName {
		t.Errorf("preset.path is %v and setting.file is %v, want %s", preset["path"], setting["file"], presetName)
	}
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if want := "sha256:" + hex.EncodeToString(sum[:]); m["wasm"] != want {
		t.Errorf("manifest.json carries %v, not %q: rebuild plugin.wasm and write its digest", m["wasm"], want)
	}
}
