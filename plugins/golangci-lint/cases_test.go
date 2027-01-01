package main

import (
	"encoding/json"
	"flag"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var update = flag.Bool("update", false, "write testdata/cases from the plugin's answers; a person reads the diff")

// kase is one case of testdata/cases: a request, and the response the plugin gives to it. Its role is read from the
// response: an ok is a case the plugin serves, an error is one it refuses.
type kase struct {
	name, op string
	body     any
}

const linters = `{"Enabled":[{"Name":"govet"},{"Name":"errcheck"}],"Disabled":[{"Name":"revive"}]}`

func gathered(have []wire.Result, cs ...wire.Config) wire.Gathered {
	return wire.Gathered{ToolVersion: "2.15.0", Config: append([]wire.Config{}, cs...), Have: append([]wire.Result{}, have...)}
}

func cases() []kase {
	run := wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(linters)}, Exit: new(int), Stderr: &wire.Bytes{Data: []byte{}}, Cut: new(bool), Files: []wire.File{}}
	formattersRun := run
	formattersRun.Step, formattersRun.Stdout = 1, &wire.Bytes{Data: []byte(`{"Enabled":[],"Disabled":[{"Name":"gofumpt"}]}`)}
	gofumptOn := formattersRun
	gofumptOn.Stdout = &wire.Bytes{Data: []byte(`{"Enabled":[{"Name":"gofumpt"}],"Disabled":[{"Name":"gofmt"}]}`)}
	pl := func(round int, g wire.Gathered) wire.PlanRequest {
		return wire.PlanRequest{Gathered: g, For: wire.ForConfig, Target: "source", Round: round}
	}
	custom := "linters:\n  settings:\n    custom:\n      mine:\n        type: module\n"
	return []kase{
		{"3-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", "version: \"2\"\n")))},
		{"4-plan", "plan", pl(0, gathered(nil))},
		{"5-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", custom)))},
		{"6-plan", "plan", pl(0, gathered(nil, cfg(".golangci.yml", "linters:\n  a: 1\nLinters:\n  b: 2\n")))},
		{"7-plan", "plan", pl(0, gathered(nil, cfg(".golangci.toml", "a = 1\n")))},
		{"8-plan", "plan", pl(0, gathered(nil, wire.Config{Path: ".golangci.yml"}))},
		{"9-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Result{run, formattersRun}, cfg(".golangci.yml", "linters:\n  settings:\n    Revive:\n      rules: []\n")), Target: "source"}},
		{"10-entries", "entries", wire.EntriesRequest{Gathered: gathered(nil, cfg(".golangci.yml", "linters:\n  default: standard\n  enable: [revive]\n")), Target: "source"}},
		{"29-build", "build", atRoot(noSettings(),
			wire.PresetEntry{Key: "gofumpt", Target: "source", Severity: wire.SeverityError, Rules: []string{"code.format.1"}},
			wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}})},
		{"30-entries", "entries", wire.EntriesRequest{Gathered: gathered([]wire.Result{run, gofumptOn}, cfg(".golangci.yml", "formatters:\n  enable: [gofumpt]\n")), Target: "source"}},
		{"12-build", "build", atRoot(noSettings(),
			wire.PresetEntry{Key: "govet", Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(`true`), Options: json.RawMessage(`[1]`), Rules: []string{"go.govet.1"}})},
		{"11-build", "build", atRoot(settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`),
			wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			wire.PresetEntry{Key: "gocritic", Target: "source", Severity: wire.SeverityWarning, Trial: true, Rules: []string{"go.err.2"}},
			wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.deps.1"}})},
		// A linter bound by several rules, in the one entry the engine sends for it: its comment
		// names all six, the ids depguard carries in gragas's committed .golangci.yml. The linter is gocritic, which the
		// recorded run has on, as C23 reads a preset back through that run and matches an entry by its key alone
		// (depguard's own case, and a key in two entries, are preset_test.go's).
		{"17-build", "build", atRoot(settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`),
			wire.PresetEntry{Key: "gocritic", Target: "source", Severity: wire.SeverityError, Rules: []string{"tests.doubles.2", "arch.shared.7", "go.style.5", "arch.ports.11", "cli.look.1", "arch.ports.24"}},
			wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.deps.1"}})},
		// The rulebook's settings.yml joined with the bindings, and one that says what the bindings decide.
		{"21-build", "build", atRoot(settingsOfText(`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"os/exec","desc":"no"}]}}}}}}`),
			wire.PresetEntry{Key: "depguard", Target: "source", Severity: wire.SeverityError, Options: json.RawMessage(`{"rules":{"main":{"deny":[{"desc":"no","pkg":"os/exec"}]}}}`), Rules: []string{"go.deps.1"}},
			wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}},
			wire.PresetEntry{Key: "gocritic", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.2"}})},
		{"22-build", "build", atRoot(settingsOfText(`{"linters":{"enable":["govet"]}}`))},
		// The project has a stricter line length than the built file, and a linter the rulebook does not have.
		{"25-compare", "compare", wire.CompareRequest{ToolVersion: "2.15.0",
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "lll", Target: "source", Severity: wire.SeverityError, Options: json.RawMessage(`{"line-length":120}`), Rules: []string{"go.style.5"}}, Files: []string{}, Exempt: []string{}}}}},
			Built:    []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(`{"linters":{"enable":["lll"],"settings":{"lll":{"line-length":120}}}}`)}}},
			Own:      []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte("linters:\n  enable: [lll, godox]\n  settings:\n    lll:\n      line-length: 100\n")}}},
			Results:  []wire.Result{}}},
		// The same text under five settings that no rule names, and one row under the two lists that drop a finding.
		{"32-compare", "compare", wire.CompareRequest{ToolVersion: "2.15.0",
			Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{
				{PresetEntry: wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}}, Files: []string{}, Exempt: []string{}},
				{PresetEntry: wire.PresetEntry{Key: "gofumpt", Target: "source", Severity: wire.SeverityError, Rules: []string{"code.format.1"}}, Files: []string{}, Exempt: []string{}}}}},
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(`{"linters":{"enable":["errcheck"]},"formatters":{"enable":["gofumpt"]}}`)}}},
			Own: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(`linters:
  exclusions:
    paths: [internal/old/]
    paths-except: [internal/old/]
    generated: lax
    rules:
      - {linters: [errcheck], path: ^a/, severity: info}
formatters:
  exclusions:
    paths: [internal/old/]
    generated: lax
severity:
  rules:
    - {linters: [errcheck], path: ^a/, severity: info}
`)}}},
			Results: []wire.Result{}}},
		{"13-rank", "rank", wire.RankRequest{ToolVersion: "2.15.0", Pairs: []wire.Pair{
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`true`), Found: json.RawMessage(`false`)},
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`false`), Found: json.RawMessage(`true`)},
			{Key: "govet", Aspect: wire.AspectValue, Preset: json.RawMessage(`true`), Found: json.RawMessage(`true`)}}}},
	}
}

// atRoot asks build for one package at the repository's root, with nothing decided: the read-back of `gragas plugin
// test` (C23) holds such a build to its entries. Each list is there, since the contract takes no null.
func atRoot(settings []wire.File, entries ...wire.PresetEntry) wire.BuildRequest {
	pkg := wire.BuildPackage{Tags: []string{}, Entries: []wire.BuildEntry{}}
	for _, e := range entries {
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: e, Files: []string{}, Exempt: []string{}})
	}
	return wire.BuildRequest{ToolVersion: "2.15.0", VersionFrom: "installed", Inputs: settings, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{pkg}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{},
		Shown: []wire.RuleChange{}}
}

// served is the plugin as main serves it.
func served() (plugin.Plugin, error) { return newPlugin(adapter) }

// TestCases holds the cases this file builds to their requests and to the plugin's answers.
func TestCases(t *testing.T) {
	var all []plugintest.Case
	for _, k := range cases() {
		all = append(all, plugintest.Case{Name: k.name, Op: wire.Op(k.op), Body: k.body})
	}
	plugintest.Cases(t, served, filepath.Join(bundle, "testdata", "cases"), all, *update)
}

// Every recorded case is replayed here as `gragas plugin test` replays it: TestCases builds only some of them, and a
// change of an answer in another one is otherwise seen first by the hosted run.
func TestRecordedCases(t *testing.T) {
	plugintest.Replay(t, served, filepath.Join(bundle, "testdata", "cases"), *update)
}
