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
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "6.0.0"

var update = flag.Bool("update", false, "write the testdata/cases and default-rules.txt that this package makes; a person reads the diff")

// own is a config of the project's own rules, with no default ones: planted is reported, helper never is. Its regex is
// of no secret's shape, so the case files carry nothing the repository's own scan reads as one.
const own = `title = "own rules"

[extend]
useDefault = true

[[rules]]
id = "planted"
description = "A planted token"
regex = '''PLANTED_[0-9]{6}'''
keywords = ["planted_"]

[[rules]]
id = "helper"
description = "Required by another rule, never reported"
regex = '''HELPER_[0-9]{6}'''
skipReport = true
`

// planted is the report of a run over a planted fixture, with --redact: one leak in the fixture, and one in the
// config, which sits in the folder scanned and is not a fixture.
const planted = `[
 {"RuleID": "planted", "Description": "A planted token", "StartLine": 3, "EndLine": 3, "StartColumn": 10, "EndColumn": 23,
  "Match": "REDACTED", "Secret": "REDACTED", "File": "/scratch/src/planted.txt", "SymlinkFile": "", "Commit": "",
  "Entropy": 3.8, "Author": "", "Email": "", "Date": "", "Message": "", "Tags": [], "Fingerprint": "src/planted.txt:planted:3"},
 {"RuleID": "planted", "Description": "A planted token", "StartLine": 6, "EndLine": 6, "StartColumn": 1, "EndColumn": 9,
  "Match": "REDACTED", "Secret": "REDACTED", "File": "/scratch/.gitleaks.toml", "SymlinkFile": "", "Commit": "",
  "Entropy": 3.1, "Author": "", "Email": "", "Date": "", "Message": "", "Tags": [], "Fingerprint": ".gitleaks.toml:planted:6"}
]
`

// fatal is gitleaks's line for a config it cannot load, colour codes and all, as 8.30.1 prints it with --no-color.
const fatal = "\x1b[90m2:10AM\x1b[0m \x1b[31mFTL\x1b[0m \x1b[1mFailed to load config\x1b[0m \x1b[36merror=\x1b[0m\x1b[31m\x1b[1m\"unable to load config due to extend.path and extend.useDefault being set\"\x1b[0m\x1b[0m\n"

// extendsBase is a config that extends base.toml, a file of the project's own, by a path relative to the working folder.
const extendsBase = "[extend]\npath = \"base.toml\"\ndisabledRules = [\"helper\"]\n\n[[rules]]\nid = \"mine\"\nregex = '''MINE_[0-9]{6}'''\n"

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	if config == nil {
		config = []wire.Config{}
	}
	return wire.Gathered{ToolVersion: "8.30.1", Scratch: "/scratch", Config: config, Have: append([]wire.Result{}, have...)}
}

// windows is a request's gathered state as gragas sends it on Windows, the scratch folder in the system's own form.
func windows(g wire.Gathered) wire.Gathered {
	g.Scratch = `C:\scratch`
	return g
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
	cfg := []wire.Config{conf(".gitleaks.toml", own)}
	one := func(text string) wire.Gathered { return gathered([]wire.Config{conf(".gitleaks.toml", text)}) }
	fx := []string{"src/planted.txt", "src/clean.txt"}
	return []kase{
		{"1-plan", "plan", pl(wire.ForConfig, gathered(cfg))},
		{"2-plan", "plan", pl(wire.ForConfig, gathered(nil))},
		{"3-plan", "plan", pl(wire.ForRun, gathered(cfg), fx...)},
		{"4-plan", "plan", pl(wire.ForRun, gathered(nil), fx...)},
		// A config that reaches beyond its one file, before any step.
		{"5-plan", "plan", pl(wire.ForConfig, one("[extend]\npath = \"base.toml\"\n"))},
		{"6-plan", "plan", pl(wire.ForConfig, one("[extend]\nurl = \"https://example.test/rules.toml\"\n"))},
		{"7-plan", "plan", pl(wire.ForConfig, one("[[rules]]\nid = \"\"\nregex = '''x'''\n"))},
		{"8-plan", "plan", pl(wire.ForConfig, one("[[rules]]\nid = \n"))},
		{"9-plan", "plan", pl(wire.ForConfig, one("[[rules]]\ndescription = \"no id\"\nregex = '''x'''\n"))},
		// gitleaks reads keys in lower case, so these are one key to it, given twice.
		{"10-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\nUseDefault = false\n"))},
		{"11-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = \"yes\"\n"))},
		{"12-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".gitleaksignore", "src/a.txt:planted:1\n")}))},
		{"13-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".gitleaks.toml", own), conf("more.toml", own)}))},
		{"14-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf("gitleaks.yaml", "title: x\n")}))},
		{"15-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{{Path: ".gitleaks.toml"}}))},
		{"16-plan", "plan", pl(wire.ForRun, gathered(cfg), "src/.gitleaksignore")},
		{"17-plan", "plan", pl(wire.ForRun, gathered(cfg), "../outside.txt")},
		// On a file system that folds case, this fixture is the config placed for a project that names none.
		{"18-plan", "plan", pl(wire.ForRun, gathered(nil), ".GITLEAKS.toml")},
		{"19-plan", "plan", pl(wire.ForRun, gathered(cfg))},
		{"20-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForConfig, Target: "config"}},
		{"21-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Target: "source"}},
		{"22-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg, ran(1, "", fatal, false)), Target: "source"}},
		{"23-entries", "entries", wire.EntriesRequest{Gathered: gathered(cfg), Target: "source"}},
		// No config: the default rules of the release, every one on.
		{"24-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, ran(0, "[]\n", "", false)), Target: "source"}},
		{"25-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, planted, "", false)), Fixtures: fx}},
		{"26-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Fixtures: fx}},
		{"27-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(2, "", "panic: regexp: Compile(`a((`): error parsing regexp: missing closing ): `a((`\n\ngoroutine 1 [running]:\n", false)), Fixtures: fx}},
		{"28-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, planted[:200], "", true)), Fixtures: fx}},
		// A relative [extend] path resolves inside the working folder, to a file the config set holds; an absolute path and one
		// that leaves the folder are refused.
		{"30-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".gitleaks.toml", extendsBase), conf("base.toml", own)}))},
		{"31-plan", "plan", pl(wire.ForConfig, one("[extend]\npath = \"/etc/rules.toml\"\n"))},
		{"32-plan", "plan", pl(wire.ForConfig, one("[extend]\npath = \"../rules.toml\"\n"))},
		{"33-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", extendsBase), conf("base.toml", own)}, ran(0, "[]\n", "", false)), Target: "source"}},
		{"34-build", "build", buildOf("Generated by gragas from the rulebook. Regenerate it, never change it by hand.", []wire.BuildPackage{})},
		{"35-build", "build", buildOf("Generated by gragas from the rulebook. Regenerate it, never change it by hand.", []wire.BuildPackage{{Folder: "", Tags: []string{}, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "generic-api-key", Target: "source", Severity: wire.SeverityError, Options: wire.Value(`"x"`), Rules: []string{"sec.gitleaks.1"}}, Files: []string{}, Exempt: []string{}}}}})},
		{"36-build", "build", buildOf("Generated by gragas from the rulebook. Regenerate it, never change it by hand.", []wire.BuildPackage{{Folder: "", Tags: []string{}, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "generic-api-key", Target: "source", Severity: wire.SeverityError, Value: wire.Value(`"x"`), Rules: []string{"sec.gitleaks.1"}}, Files: []string{}, Exempt: []string{}}}}})},
		{"37-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", "[extend]\npath = \"base.toml\"\n"), conf("base.toml", "[extend]\nuseDefault = true\ndisabledRules = [\"generic-api-key\"]\n\n[[rules]]\nid = \"base-rule\"\nregex = '''BASE_[0-9]{6}'''\n")}, ran(0, "[]\n", "", false)), Target: "source"}},
		{"38-build", "build", buildOf("one\n[extend]\npath = \"/etc/x\"", []wire.BuildPackage{})},
		{"29-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, "null\n", "", false)), Fixtures: fx}},
		// An allowlist in any form, a rule under a default rule's id, a key the plugin does not serve and a config without the
		// default rules are each refused, in the config and in the file it extends.
		{"39-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\n\n[allowlist]\npaths = ['''x''']\n"))},
		{"40-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\n\n[[allowlists]]\ntargetRules = [\"generic-api-key\"]\npaths = ['''x''']\n"))},
		{"41-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\n\n[[rules]]\nid = \"mine\"\nregex = '''x'''\n[[rules.allowlists]]\npaths = ['''x''']\n"))},
		{"42-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\n\n[[rules]]\nid = \"generic-api-key\"\nentropy = 8.0\n"))},
		{"43-plan", "plan", pl(wire.ForConfig, one("[extend]\nuseDefault = true\n\n[[rules]]\nid = \"mine\"\nregex = '''x'''\nenabled = false\n"))},
		{"44-plan", "plan", pl(wire.ForConfig, one("[[rules]]\nid = \"mine\"\nregex = '''x'''\n"))},
		{"45-plan", "plan", pl(wire.ForConfig, gathered([]wire.Config{conf(".gitleaks.toml", extendsBase), conf("base.toml", own+"\n[allowlist]\npaths = ['''x''']\n")}))},
		// A leak is waived only by the comment with an id on the line it starts on: not bare, not with no id, not from the line
		// above. Both leaks on the waived line are dropped. A leak in a file the run did not hand back stands.
		{"46-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, leaks("src/a.txt", 1, 2, 3, 3, 5), "", false), second(wire.File{Path: "src/a.txt", Data: wire.Bytes{Data: []byte(commented)}})), Fixtures: []string{"src/a.txt"}}},
		// What gitleaks did not scan is named, after the leaks it did find.
		{"47-findings", "findings", wire.FindingsRequest{Gathered: gathered(cfg, ran(0, planted, unreadLog, false)), Fixtures: []string{"src/planted.txt", "src/tool", "src/dist.tar.gz", "src/locked.txt", "src/vendor/a.js", "src/empty.txt"}}},
		// The second round collects the fixtures the report names, and is done with none named.
		{"48-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg, ran(0, leaks("src/a.txt", 1, 2, 3, 3, 5), "", false)), For: wire.ForRun, Target: "source", Round: 1, Fixtures: []string{"src/a.txt", "src/clean.txt"}}},
		{"49-plan", "plan", wire.PlanRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), For: wire.ForRun, Target: "source", Round: 1, Fixtures: []string{"src/a.txt", "src/clean.txt"}}},
		{"50-plan", "plan", wire.PlanRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", extendsBase), conf("base.toml", own)}), For: wire.ForRun, Target: "source", Round: 0, Fixtures: []string{"base.toml"}}},
	}
}

// buildOf is a build request of these packages, with nothing left out, changed or owned.
func buildOf(mark string, packages []wire.BuildPackage) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "8.30.1", VersionFrom: "manifest", Places: map[string]wire.Value{}, Mark: mark, Packages: packages, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{},
		Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, Inputs: []wire.File{}, Own: []wire.File{}}
}

// commented holds the waiver comment in each way it can stand: bare on line 1, with no id on line 2, with an id on line
// 3, and on line 4, above the leak of line 5.
const commented = "a // gitleaks:allow\nb // gitleaks:allow gragas waiver \nc // gitleaks:allow gragas waiver w-1\n// gitleaks:allow gragas waiver w-2\ne\n"

// leaks is a report of one leak of the planted rule at each line.
func leaks(file string, lines ...int) string {
	out := make([]string, len(lines))
	for i, n := range lines {
		out[i] = fmt.Sprintf(`{"RuleID": "planted", "Description": "A planted token", "StartLine": %d, "StartColumn": %d, "File": "/scratch/%s"}`, n, i+1, file)
	}
	return "[" + strings.Join(out, ",") + "]\n"
}

// unreadLog is gitleaks's debug log of a run that skipped files. The config it skips is no fixture.
const unreadLog = "3:35AM DBG skipping file: global allowlist path=/scratch/.gitleaks.toml\n" +
	"3:35AM DBG skipping empty file path=/scratch/src/empty.txt\n" +
	"3:35AM DBG skipping binary file mime_type=application/x-executable path=/scratch/src/tool\n" +
	"3:35AM WRN skipping file: permission denied path=/scratch/src/locked.txt\n" +
	"3:35AM DBG skipping directory: global allowlist path=/scratch/src/vendor\n" +
	"3:35AM WRN leaks found: 2\n"

// second is the result of the second round, which hands files back.
func second(files ...wire.File) wire.Result {
	r := ran(0, "8.30.1\n", "", false)
	r.Round, r.Files = 1, files
	return r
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
// them. The recorded cases (made by `gragas plugin record`) are held by TestRecordedCases.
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

// TestRecordedCases replays every case in testdata/cases, those made by -update and those `gragas plugin record` made:
// the answer is the committed one, a second run gives the same bytes, and a field the contract does not know changes
// nothing.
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

// TestNoMatchedText holds every answer to carrying none of what a rule matched: a finding's message is its rule's
// description, and a report's Match and Secret are never read, redacted or not.
func TestNoMatchedText(t *testing.T) {
	leaked := strings.ReplaceAll(planted, "REDACTED", "PLANTED_424242")
	req := envelope(t, kase{"leaked", "findings", wire.FindingsRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", own)}, ran(0, leaked, "", false)), Fixtures: []string{"src/planted.txt"}}})
	got := string(answer(t, req))
	if strings.Contains(got, "PLANTED_424242") {
		t.Fatalf("an answer carries the text a rule matched: %s", got)
	}
	if !strings.Contains(got, `"key":"planted"`) {
		t.Fatalf("no finding: %s", got)
	}
}

// TestWindowsScratch: on Windows gragas names the scratch folder with backslashes and gitleaks reports each path with
// slashes, so the two are compared in one form: the planted leak is one finding at its fixture, not dropped.
func TestWindowsScratch(t *testing.T) {
	report := strings.ReplaceAll(planted, `"/scratch/`, `"C:/scratch/`)
	req := envelope(t, kase{"windows", "findings", wire.FindingsRequest{Gathered: windows(gathered([]wire.Config{conf(".gitleaks.toml", own)}, ran(0, report, "", false))), Fixtures: []string{"src/planted.txt", "src/clean.txt"}}})
	got := string(answer(t, req))
	if !strings.Contains(got, `"ran":true`) || strings.Count(got, `"key":"planted"`) != 1 || !strings.Contains(got, `"path":"src/planted.txt"`) {
		t.Fatalf("want one finding at src/planted.txt: %s", got)
	}
}

// TestLeakOutsideTheFixtures: a leak in a file that is neither a fixture nor the config is never dropped. The run did
// not scan what the plan placed, so it did not run, and the answer names the path.
func TestLeakOutsideTheFixtures(t *testing.T) {
	req := envelope(t, kase{"outside", "findings", wire.FindingsRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", own)}, ran(0, planted, "", false)), Fixtures: []string{"src/clean.txt"}}})
	got := string(answer(t, req))
	if !strings.Contains(got, `"ran":false`) || !strings.Contains(got, "src/planted.txt") || strings.Contains(got, `"key":"planted"`) {
		t.Fatalf("want ran:false naming src/planted.txt: %s", got)
	}
}

// TestAFailedRunWithAListIsNotClean: a run that did not exit 0 did not finish its scan, even when stdout holds a JSON
// list, so its answer is ran:false: an empty list is never read as a clean scan, nor a list as the scan's findings.
func TestAFailedRunWithAListIsNotClean(t *testing.T) {
	for _, report := range []string{"[]\n", planted} {
		req := envelope(t, kase{"failed-list", "findings", wire.FindingsRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", own)}, ran(1, report, "", false)), Fixtures: []string{"src/planted.txt"}}})
		got := string(answer(t, req))
		if !strings.Contains(got, `"ran":false`) || !strings.Contains(got, "exited 1") || strings.Contains(got, `"key":"planted"`) {
			t.Fatalf("want ran:false for a run that exited 1 with a list on stdout: %s", got)
		}
	}
}

// TestEntriesOfTheDefaults: every default rule is an entry, on but those disabledRules names; a rule of the config's own
// is on beside them, and skipReport is off. No config at all is the defaults.
func TestEntriesOfTheDefaults(t *testing.T) {
	defaults := defaultRules()
	text := "[Extend]\nUseDefault = true\nDisabledRules = [\"generic-api-key\", \"aws-access-token\", \"no-such-rule\"]\n\n" +
		"[[rules]]\nid = \"planted\"\nregex = '''PLANTED_[0-9]{6}'''\n\n" +
		"[[rules]]\nid = \"helper\"\nregex = '''x'''\nskipReport = true\n"
	for name, cfg := range map[string][]wire.Config{"with a config": {conf(".gitleaks.toml", text)}, "with none": nil} {
		t.Run(name, func(t *testing.T) {
			resp, err := Gitleaks{}.Entries(wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Target: "source"})
			if err != nil {
				t.Fatal(err)
			}
			on := map[string]bool{}
			for _, e := range resp.Entries {
				if _, twice := on[e.Key]; twice {
					t.Fatalf("%s twice", e.Key)
				}
				on[e.Key] = e.On
				if e.On != (e.Severity == wire.SeverityError) {
					t.Errorf("%s: on %v with severity %q", e.Key, e.On, e.Severity)
				}
			}
			want := map[string]bool{}
			for _, id := range defaults {
				want[id] = true
			}
			if cfg != nil {
				want["generic-api-key"] = false
				want["aws-access-token"] = false
				want["planted"], want["helper"] = true, false
			}
			if !reflect.DeepEqual(on, want) {
				t.Errorf("entries differ from the %d defaults as the config changes them", len(defaults))
				for k, v := range want {
					if got, ok := on[k]; !ok || got != v {
						t.Errorf("%s: got %v (present %v), want %v", k, got, ok, v)
					}
				}
			}
		})
	}
}

// TestManifestDigest holds plugin.json's wasm to the plugin.wasm beside it (README.md of plugins/ gives the build).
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
	if m["tool_versions"] != toolVersions {
		t.Errorf("plugin.json tool_versions is %v, want %q", m["tool_versions"], toolVersions)
	}
	progs, _ := m["programs"].([]any)
	if len(progs) != 1 {
		t.Fatalf("want one program grant, got %v", progs)
	}
	if g, _ := progs[0].(map[string]any); g["versions"] != toolVersions {
		t.Errorf("the gitleaks grant does not carry versions %q: %v", toolVersions, g)
	}
}

// TestOutsideTheRange: a request for another tool version answers unsupported, for every operation.
func TestOutsideTheRange(t *testing.T) {
	for _, v := range []string{"8.30.0", "8.30.2", "8.31.0", "9.0.0"} {
		for _, op := range []string{"plan", "entries", "findings"} {
			body := `{"tool_version":"` + v + `","config":[],"have":[],"for":"config","target":"source","round":0,"fixtures":[]}`
			got := string(answer(t, []byte(`{"contract":4,"features":[],"op":"`+op+`","body":`+body+`}`)))
			if !strings.Contains(got, `"code":"unsupported"`) {
				t.Errorf("%s at %s: %s, want unsupported", op, v, got)
			}
		}
	}
}
