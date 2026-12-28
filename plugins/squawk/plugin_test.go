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
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "5.0.0"

var update = flag.Bool("update", false, "write the testdata/cases that this package makes; a person reads the diff")

const own = "included_rules = [\"require-timeout-settings\"]\nexcluded_rules = [\"prefer-robust-stmts\"]\n"

// planted is what squawk 2.75.0 printed over the planted migration, as the record job stored it in case 22; it
// counts lines and columns from 0.
var planted = func() string {
	b, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "22-findings", "request.json"))
	var r struct {
		Body struct {
			Have []struct{ Stdout struct{ Text string } }
		}
	}
	if err == nil {
		err = json.Unmarshal(b, &r)
	}
	if err != nil || len(r.Body.Have) != 1 {
		panic(fmt.Sprintf("case 22 holds no one run: %v", err))
	}
	return r.Body.Have[0].Stdout.Text
}()

// broken is made up, as the outputs of the failed runs are: no recording holds one.
const broken = `[{"file":"/scratch/planted.sql","line":0,"column":7,"level":"Error","message":"missing comma",` +
	`"note":null,"help":null,"rule_name":"syntax-error","column_end":7,"line_end":0}]
`

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "2.75.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func ran(exit int, stdout, stderr string) wire.Result {
	cut := false
	return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte(stderr)}, Cut: &cut, Files: []wire.File{}}
}

// had is r with the files a run collects.
func had(r wire.Result, files ...string) wire.Result {
	r.Files = []wire.File{}
	for _, f := range files {
		r.Files = append(r.Files, wire.File{Path: f, Data: wire.Bytes{Data: []byte("select 1;\n")}})
	}
	return r
}

type kase struct {
	name, op string
	body     any
}

func cases() []kase {
	cfg := []wire.Config{conf(".squawk.toml", own)}
	fx := []string{"planted.sql", "clean.sql"}
	pl := func(for_ wire.For, c []wire.Config, fixtures ...string) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(c), For: for_, Target: "migration", Fixtures: fixtures}
	}
	one := func(text string) []wire.Config { return []wire.Config{conf(".squawk.toml", text)} }
	found := func(r wire.Result) wire.FindingsRequest {
		return wire.FindingsRequest{Gathered: gathered(cfg, had(r, fx...)), Fixtures: fx}
	}
	entry := func(key string, off bool) wire.BuildEntry {
		return built(key, off, "r")
	}
	build := func(entries ...wire.BuildEntry) wire.BuildRequest {
		return buildOf(wire.BuildPackage{Entries: append([]wire.BuildEntry{}, entries...)})
	}
	compare := func(ownText string, entries ...wire.BuildEntry) wire.CompareRequest {
		resp, err := Squawk{}.Build(build(entries...))
		if err != nil {
			panic(err)
		}
		return wire.CompareRequest{ToolVersion: "2.75.0", Packages: build(entries...).Packages,
			Built: []wire.File{file(builtName, resp.Files[0].Text)}, Own: []wire.File{file(".squawk.toml", ownText)}, Results: []wire.Result{}}
	}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, cfg)},
		{"2-plan", "plan", pl(wire.ForRun, nil, fx...)},
		{"3-plan", "plan", pl(wire.ForConfig, one("excluded_rules = [\"no-such-rule\"]\n"))},
		{"4-plan", "plan", pl(wire.ForConfig, one("excluded_paths = [\"*.sql\"]\n"))},
		{"5-plan", "plan", pl(wire.ForConfig, one("included_rules = \n"))},
		{"6-plan", "plan", pl(wire.ForRun, cfg, "../outside.sql")},
		{"7-plan", "plan", pl(wire.ForRun, cfg, "a[1].sql")},
		{"8-plan", "plan", pl(wire.ForRun, cfg)},
		{"9-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "")), Target: "migration"}},
		{"25-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(1, "", "Configuration error: x\n")), Target: "migration"}},
		{"11-findings", "findings", found(ran(1, planted, ""))},
		{"12-findings", "findings", found(ran(0, "[]\n", ""))},
		{"13-findings", "findings", found(ran(1, broken, ""))},
		{"14-findings", "findings", found(ran(1, "", "Failed to find files for provided patterns\n"))},
		{"15-build", "build", build(entry("require-lock-timeout", false), entry("require-statement-timeout", false), entry("require-table-schema", false), entry("prefer-robust-stmts", true))},
		{"16-build", "build", build(entry("nope", false))},
		{"17-plan", "plan", pl(wire.ForConfig, one("pg_version = \"11\"\n"))},
		{"18-plan", "plan", pl(wire.ForConfig, one("assume_in_transaction = true\n"))},
		{"19-plan", "plan", pl(wire.ForConfig, []wire.Config{conf("db{1}.toml", own)})},
		{"20-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "source"}},
		{"27-compare", "compare", compare("included_rules = [\"require-table-schema\", \"ban-char-field\"]\nexcluded_rules = [\n  \"prefer-timestamptz\",\n]\n",
			entry("require-table-schema", false), entry("prefer-timestamp-tz", false))},
		{"28-compare", "compare", compare("excluded_paths = [\"*.sql\"]\n", entry("ban-drop-column", false))},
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
		"1-plan":      {`"{scratch}/.squawk.toml"`, `"{scratch}/gragas-squawk-probe.sql"`, `"place"`},
		"2-plan":      {`"{scratch}/planted.sql"`, `"{scratch}/clean.sql"`, `"place"`},
		"3-plan":      {`"refused"`, "no-such-rule"},
		"4-plan":      {`"refused"`, "excluded_paths"},
		"5-plan":      {`"refused"`},
		"6-plan":      {`"refused"`},
		"7-plan":      {`"refused"`, "pattern"},
		"8-plan":      {`"refused"`},
		"25-entries":  {"did not load the config"},
		"11-findings": {`"ran":true`, `"key":"require-concurrent-index-creation"`, `"line":1`, `"column":1`, `"path":"planted.sql"`},
		"12-findings": {`"ran":true`, `"findings":[]`},
		"13-findings": {`"ran":true`, `"key":"syntax-error"`},
		"14-findings": {`"ran":false`, "exited 1"},
		"15-build":    {`included_rules = [\"require-table-schema\"]`, `excluded_rules = [\"adding-field-with-default\"`, `\"prefer-robust-stmts\"`},
		"16-build":    {`"refused"`},
		"17-plan":     {`"refused"`, "pg_version"},
		"18-plan":     {`"refused"`, "assume_in_transaction"},
		"19-plan":     {`"refused"`, "brace"},
		"20-plan":     {"migration target"},
		"27-compare":  {`"verdict":"covered"`, `"verdict":"weaker"`, `"looser":true`, `"line":3`, `"verdict":"extra"`},
		"28-compare":  {`"unread"`, "excluded_paths"},
	} {
		got := served(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s does not hold %s", name, got, w)
			}
		}
	}
}

// TestEveryRun holds the runs to the fixtures: 16 to a run, each collecting its own, and every one of them there
// after it. Risk: a file squawk cannot find passes unread beside one it linted.
func TestEveryRun(t *testing.T) {
	cfg := []wire.Config{conf(".squawk.toml", own)}
	var fx []string
	for i := range perRun + 1 {
		fx = append(fx, fmt.Sprintf("%d.sql", i))
	}
	planFor := func(files []string) (wire.PlanResponse, error) {
		return Squawk{}.Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForRun, Target: "migration", Fixtures: files})
	}
	plan, err := planFor(fx)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("%d runs for %d fixtures", len(plan.Steps), len(fx))
	}
	for i, batch := range [][]string{fx[:perRun], fx[perRun:]} {
		run := plan.Steps[i].Run
		if !slices.Equal(run.Collect, batch) || run.Argv[len(run.Argv)-1] != "{scratch}/"+batch[len(batch)-1] {
			t.Errorf("run %d lints %v and collects %v, want %v", i, run.Argv, run.Collect, batch)
		}
	}
	clean := func(files []string) wire.Result { return had(ran(0, "[]\n", ""), files...) }
	first, second := clean(fx[:perRun]), clean(fx[perRun:])
	for name, c := range map[string]struct {
		have []wire.Result
		ran  bool
	}{
		"both runs":                  {[]wire.Result{first, second}, true},
		"a run short":                {[]wire.Result{first}, false},
		"a run more":                 {[]wire.Result{first, second, second}, false},
		"a file lost":                {[]wire.Result{clean(fx[1:perRun]), second}, false},
		"the second run's lost":      {[]wire.Result{first, clean(nil)}, false},
		"a failed run beside a good": {[]wire.Result{first, had(ran(1, "", "x\n"), fx[perRun:]...)}, false},
	} {
		got, err := Squawk{}.Findings(wire.FindingsRequest{Gathered: gathered(cfg, c.have...), Fixtures: fx})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ran != c.ran {
			t.Errorf("%s: ran %v (%s), want %v", name, got.Ran, got.Why, c.ran)
		}
	}
	if _, err := planFor(make([]string, perRun*maxRuns+1)); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Errorf("too many files: %v", err)
	}
}

// TestEntries holds each rule on or off as the config leaves it: the alias turns its two rules on, an exclusion turns
// a default rule off, and an opt-in rule no list names stays off.
func TestEntries(t *testing.T) {
	resp, err := Squawk{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".squawk.toml", own)}, ran(0, "[]\n", "")), Target: "migration"})
	if err != nil {
		t.Fatal(err)
	}
	on := map[string]bool{}
	for _, e := range resp.Entries {
		if _, twice := on[e.Key]; twice {
			t.Fatalf("%s twice", e.Key)
		}
		on[e.Key] = e.On
	}
	for key, want := range map[string]bool{syntaxError: true, "require-lock-timeout": true, "require-statement-timeout": true,
		"ban-drop-column": true, "prefer-robust-stmts": false, "require-table-schema": false} {
		if got, ok := on[key]; !ok || got != want {
			t.Errorf("%s: on %v (listed %v), want %v", key, got, ok, want)
		}
	}
	if _, ok := on[alias]; ok {
		t.Errorf("%s is an entry, and no finding carries it", alias)
	}
}

// built is one entry of a build's package.
func built(key string, off bool, rules ...string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "migration", Off: off, Rules: rules}, Files: []string{}, Exempt: []string{}}
	if !off {
		e.Severity = wire.SeverityError
	}
	return e
}

func buildOf(packages ...wire.BuildPackage) wire.BuildRequest {
	for i := range packages {
		packages[i].Tags = []string{}
	}
	return wire.BuildRequest{ToolVersion: "2.75.0", VersionFrom: "manifest", Mark: markGenerated, Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: packages,
		Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
}

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

// TestBuildRefusesTheAlias holds that a build names rules that are entries: the alias would read back as its two
// rules, so the entries of the built file would never be the ones asked for.
func TestBuildRefusesTheAlias(t *testing.T) {
	_, err := Squawk{}.Build(buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{built(alias, false, "r")}}))
	if err == nil || !strings.Contains(err.Error(), "require-lock-timeout and require-statement-timeout") {
		t.Errorf("%v, want a refusal that names the two rules", err)
	}
}

// TestNotDone holds what one config for a run cannot carry out: a warning, a rule of one folder alone, a rule left
// out of a folder below. Risk: a project told a rule warns, or is off, where squawk fails the run.
func TestNotDone(t *testing.T) {
	warn := built("require-table-schema", false, "warns")
	warn.Severity = wire.SeverityWarning
	req := buildOf(
		wire.BuildPackage{Folder: "", Entries: []wire.BuildEntry{built("ban-drop-column", false, "kept")}},
		wire.BuildPackage{Folder: "db", Entries: []wire.BuildEntry{warn}},
	)
	req.LeftOut = []wire.RuleLeftOut{{Rule: "kept", Folders: []string{"old"}, Until: "2027-01-01"}}
	resp, err := Squawk{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, n := range resp.NotDone {
		got[n.Rule+" "+n.What+" "+strings.Join(n.Folders, ",")] = true
	}
	for _, want := range []string{"warns level-warn db", "kept leave-out-folder old", "kept exempt db", "warns exempt "} {
		if !got[want] {
			t.Errorf("not_done %v does not hold %q", got, want)
		}
	}
}

// TestLeftOut holds that a rule left out everywhere, or at report everywhere, is not in the built file, and that
// what is at report is written apart.
func TestLeftOut(t *testing.T) {
	req := buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{built("require-table-schema", false, "gone"), built("ban-char-field", false, "seen")}})
	req.LeftOut = []wire.RuleLeftOut{{Rule: "gone", Folders: []string{}, Until: "2027-01-01"}}
	req.Level = []wire.RuleLevel{{Rule: "seen", Level: wire.SetReport, Folders: []string{}}}
	resp, err := Squawk{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resp.Files[0].Text, "included_rules") {
		t.Errorf("the built file holds a rule that is out: %s", resp.Files[0].Text)
	}
	if len(resp.Files) != 2 || resp.Files[1].Path != shownName || !strings.Contains(resp.Files[1].Text, "seen") {
		t.Errorf("files %+v, want the report apart", resp.Files)
	}
}

// TestReadBack holds that the config a build writes turns on the rules its entries turn on, and no other but
// syntax-error and unused-ignore, which no config sets.
func TestReadBack(t *testing.T) {
	var entries []wire.BuildEntry
	for _, key := range []string{"require-lock-timeout", "require-statement-timeout", "require-table-schema"} {
		entries = append(entries, built(key, false, "r"))
	}
	entries = append(entries, built("prefer-robust-stmts", true, "r"))
	resp, err := Squawk{}.Build(buildOf(wire.BuildPackage{Entries: entries}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := Squawk{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".squawk.toml", resp.Files[0].Text)}, ran(0, "[]\n", "")), Target: "migration"})
	if err != nil {
		t.Fatal(err)
	}
	var on []string
	for _, e := range got.Entries {
		if e.On {
			on = append(on, e.Key)
		}
	}
	slices.Sort(on)
	want := append([]string{syntaxError, unusedIgnore, "require-table-schema"}, aliased...)
	slices.Sort(want)
	if !slices.Equal(on, want) {
		t.Errorf("on is %v, want %v", on, want)
	}
}

func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestManifest holds the manifest to the code: the version range, the file the build writes, and no config file run as
// code (squawk reads TOML alone). The wasm digest is that of the plugin.wasm beside it.
func TestManifest(t *testing.T) {
	m := manifest(t)
	if m["tool_versions"] != toolVersions {
		t.Errorf("tool_versions is %v, want %q", m["tool_versions"], toolVersions)
	}
	if got, ok := m["code_configs"].([]any); !ok || len(got) != 0 {
		t.Errorf("code_configs is %v, want an empty list", m["code_configs"])
	}
	if got := m["config_loads_code"]; got != false {
		t.Errorf("config_loads_code is %v, want false", got)
	}
	// script_at is a pointer into squawk-cli's package.json, whose bin names "squawk".
	programs, _ := m["programs"].([]any)
	if len(programs) != 1 {
		t.Fatalf("programs is %v, want one", m["programs"])
	}
	if at := programs[0].(map[string]any)["script_at"]; at != "/bin/squawk" {
		t.Errorf("script_at is %v, want /bin/squawk", at)
	}
	want := []string{syntaxError, "unused-ignore"}
	var got struct {
		Build struct {
			Readback struct{ Defaults []string }
		}
	}
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err == nil {
		err = json.Unmarshal(data, &got)
	}
	if err != nil || !slices.Equal(got.Build.Readback.Defaults, want) {
		t.Errorf("build.readback.defaults is %v (%v), want %v", got.Build.Readback.Defaults, err, want)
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

// TestUnreadName holds unused-ignore, which squawk prints and no config can name: a config that holds it
// does not load. Risk: a built file the tool refuses, or an entry off for a rule that runs.
func TestUnreadName(t *testing.T) {
	for _, list := range []string{"included_rules", "excluded_rules"} {
		_, err := readConfig([]wire.Config{conf(".squawk.toml", list+` = ["unused-ignore"]`+"\n")})
		if err == nil || !strings.Contains(err.Error(), "no config can name") {
			t.Errorf("%s: %v, want a refusal", list, err)
		}
	}
	for name, entry := range map[string]wire.BuildEntry{
		"unbound":      built("ban-drop-column", false, "r"),
		"bound":        built("unused-ignore", false, "r"),
		"switched off": built("unused-ignore", true, "r"),
	} {
		resp, err := Squawk{}.Build(buildOf(wire.BuildPackage{Entries: []wire.BuildEntry{entry}}))
		if err != nil || strings.Contains(resp.Files[0].Text, "unused-ignore") {
			t.Errorf("%s: %v, %+v, want a built file without the name", name, err, resp.Files)
		}
	}
}

// TestProbe holds the config step to an empty file it places, never the null device, which squawk may not find on every
// system, and a fixture of that name refused. Risk: a good config read as one that did not load.
func TestProbe(t *testing.T) {
	cfg := []wire.Config{conf(".squawk.toml", own)}
	resp, err := Squawk{}.Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "migration"})
	if err != nil {
		t.Fatal(err)
	}
	run := resp.Steps[0].Run
	if len(run.Place) != 1 || run.Place[0].Path != probeName || run.Argv[len(run.Argv)-1] != "{scratch}/"+probeName {
		t.Errorf("place %+v, argv %v, want the probe placed and named", run.Place, run.Argv)
	}
	_, err = Squawk{}.Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForRun, Target: "migration", Fixtures: []string{"GRAGAS-squawk-probe.sql"}})
	if err == nil || !strings.Contains(err.Error(), "GRAGAS-squawk-probe.sql") {
		t.Errorf("%v, want a refusal of the fixture by name", err)
	}
}

// TestRecordedBuild holds the config the record job loads into the real squawk to the build's own output, so the tool
// has read every name a build writes.
func TestRecordedBuild(t *testing.T) {
	for _, k := range cases() {
		if k.name != "15-build" {
			continue
		}
		resp, err := Squawk{}.Build(k.body.(wire.BuildRequest))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(bundle, "testdata", "record", "squawk.toml"))
		if err != nil || string(got) != resp.Files[0].Text {
			t.Errorf("testdata/record/squawk.toml (%v) is not the built file of case 15:\n%s", err, resp.Files[0].Text)
		}
		return
	}
	t.Fatal("no case 15-build")
}

// gragas plugin test reads a built file back with the run of the first entries case by name that holds one, so that case
// must be a run squawk finished: a refused one there fails every read-back.
func TestTheFirstRecordedRunIsOneSquawkFinished(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*-entries"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no entries case: %v", err)
	}
	slices.Sort(dirs)
	data, err := os.ReadFile(filepath.Join(dirs[0], "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var answer struct{ Ok json.RawMessage }
	if err := json.Unmarshal(data, &answer); err != nil || answer.Ok == nil {
		t.Errorf("%s is read back from, and it is not answered ok", filepath.Base(dirs[0]))
	}
}
