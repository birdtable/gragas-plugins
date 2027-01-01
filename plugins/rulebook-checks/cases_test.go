package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const bundle = "1.0.0"

const placed = ".gragas/presets/rulebook-checks/checks.json"

var update = flag.Bool("update", false, "write the testdata/cases this package makes; a reviewer reads the diff")

type kase struct {
	name, op string
	body     any
}

// recorded is the checks.json of testdata/recordings.
func recorded(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "recordings", "8.0.0", configName))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func gathered(config []wire.Config, have ...wire.Result) wire.Gathered {
	return wire.Gathered{ToolVersion: "8.0.0", Scratch: "/scratch", Config: append([]wire.Config{}, config...), Have: append([]wire.Result{}, have...)}
}

func conf(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func entry(key string, severity wire.Severity, rules ...string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "config", Severity: severity, Rules: rules}, Files: []string{}, Exempt: []string{}}
}

func pkg(folder string, entries ...wire.BuildEntry) wire.BuildPackage {
	return wire.BuildPackage{Folder: folder, Tags: []string{}, Entries: entries}
}

func build(packages ...wire.BuildPackage) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "8.0.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: packages, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/rulebook-checks"}
}

func cases(t *testing.T) []kase {
	t.Helper()
	plan := func(config ...wire.Config) wire.PlanRequest {
		return wire.PlanRequest{Gathered: gathered(config), For: wire.ForConfig, Target: "config"}
	}
	read := wire.Result{Round: 0, Step: 0, Kind: wire.KindRead, Files: []wire.File{{Path: placed, Data: wire.Bytes{Data: recorded(t)}}}}
	sums := entry("gate-steps/module-sums", wire.SeverityError, "gates.steps.1")
	list := entry("name-lists/write-list", wire.SeverityWarning, "arch.measures.7")
	list.Files, list.Exempt = []string{"services/**"}, []string{"testdata/**"}
	off := entry("name-lists/write-list", "", "arch.measures.7")
	off.Off = true
	folders := build(pkg("", sums, entry("name-lists/write-list", wire.SeverityError, "arch.measures.7")), pkg("web", off))
	folders.LeftOut = []wire.RuleLeftOut{{Rule: "gates.steps.1", Folders: []string{"web"}, Until: "3000-01-01"}}
	value := sums
	value.Options = wire.Value(`{"level":"info"}`)
	return []kase{
		{"the placed config needs no step", "plan", plan(conf(placed, string(recorded(t))))},
		{"a config without its data is read", "plan", plan(wire.Config{Path: placed})},
		{"a config that names another file is refused", "plan", plan(conf(placed, `{"extends":"../base.json","checks":{}}`))},
		{"the entries of a read config", "entries", wire.EntriesRequest{Gathered: gathered(nil, read), Target: "config"}},
		{"one package", "build", build(pkg("", sums, list))},
		{"a folder that has a check off and a rule left out", "build", folders},
		{"an option named as a member of the entry", "build", build(pkg("", value))},
	}
}

func answer(t *testing.T, req []byte) []byte {
	t.Helper()
	var indented bytes.Buffer
	if err := json.Indent(&indented, bytes.TrimSpace(plugintest.Answer(t, New, req)), "", "  "); err != nil {
		t.Fatal(err)
	}
	return append(indented.Bytes(), '\n')
}

// TestCases holds testdata/cases to what this package answers, so gragas plugin test judges the same.
func TestCases(t *testing.T) {
	var all []plugintest.Case
	for i, k := range cases(t) {
		all = append(all, plugintest.Case{Name: fmt.Sprintf("%d-%s", i+1, k.op), Op: wire.Op(k.op), Body: k.body})
	}
	plugintest.Cases(t, New, filepath.Join(bundle, "testdata", "cases"), all, *update)
}

// A case may not hold a path that leaves the project (C7), so the refusal is held here.
func TestAPlanRefusesAConfigPathThatLeavesTheProject(t *testing.T) {
	_, err := Checks{}.Plan(wire.PlanRequest{Gathered: gathered([]wire.Config{conf("../checks.json", string(recorded(t)))}), For: wire.ForConfig, Target: "config"})
	if err == nil {
		t.Fatal("a config path that leaves the project was planned over")
	}
}
