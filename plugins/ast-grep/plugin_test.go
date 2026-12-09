package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/contract"
	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func newTest(t *testing.T) *declarative.Plugin {
	t.Helper()
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

func read(round, step int, files ...wire.File) wire.Result {
	return wire.Result{Round: round, Step: step, Kind: wire.KindRead, Files: append([]wire.File{}, files...)}
}

func plan(t *testing.T, p *declarative.Plugin, round int, have ...wire.Result) string {
	t.Helper()
	got, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{}, Have: have},
		For: wire.ForConfig, Target: "source", Round: round})
	if err != nil {
		t.Fatalf("round %d: %v", round, err)
	}
	b, _ := json.Marshal(got)
	return string(b)
}

// ruleDocs is a rule file of three rules, one document each, as the preset writes one.
const ruleDocs = "---\nid: no-eval\nlanguage: js\nseverity: error\nrule:\n  pattern: eval($A)\n" +
	"---\nid: quiet\nlanguage: js\nseverity: \"off\"\nrule:\n  pattern: x\n" +
	"---\nid: no-var\nlanguage: js\nrule:\n  pattern: var $A\n"

// TestTheConfigIsReadInTwoRounds: round 0 asks for rules.yml, not final; round 1, with it read, asks for nothing, final.
func TestTheConfigIsReadInTwoRounds(t *testing.T) {
	p := newTest(t)
	if got, want := plan(t, p, 0), `{"steps":[{"kind":"read","glob":"rules.yml"}],"final":false}`; got != want {
		t.Errorf("round 0: %s, want %s", got, want)
	}
	cfg := read(0, 0, file("rules.yml", ruleDocs))
	if got, want := plan(t, p, 1, cfg), `{"steps":[],"final":true}`; got != want {
		t.Errorf("round 1: %s, want %s", got, want)
	}
}

// TestEachDocumentIsOneEntry: the id is the key, a rule with no severity is a hint (info), and off is off. Every document
// of the one file is an entry, in the order of the file.
func TestEachDocumentIsOneEntry(t *testing.T) {
	p := newTest(t)
	got, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{}, Have: []wire.Result{
		read(0, 0, file("rules.yml", ruleDocs)),
	}}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	// The language at the top of a rule is the entry's option (options_top).
	const want = `{"entries":[{"key":"no-eval","on":true,"severity":"error","value":{"pattern":"eval($A)"},"options":{"language":"js"}},{"key":"quiet","on":false,"value":{"pattern":"x"},"options":{"language":"js"}},{"key":"no-var","on":true,"severity":"info","value":{"pattern":"var $A"},"options":{"language":"js"}}]}`
	if string(b) != want {
		t.Errorf("entries\n%s\nwant\n%s", b, want)
	}
}

// TestADocumentThatIsNotOneMappingIsRefused: a document that is a list holds no entry the read can name, so the read is
// refused and never taken for no entry.
func TestADocumentThatIsNotOneMappingIsRefused(t *testing.T) {
	p := newTest(t)
	_, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{}, Have: []wire.Result{
		read(0, 0, file("rules.yml", "---\nid: a\nrule:\n  pattern: x\n---\n- not\n- a mapping\n")),
	}}, Target: "source"})
	if err == nil {
		t.Fatal("a document that is a list was read as an entry")
	}
}

// TestTheRunNamesTheRuleFile: the run is `scan --rule rules.yml`, with no sgconfig.yml in it.
func TestTheRunNamesTheRuleFile(t *testing.T) {
	p := newTest(t)
	g, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{{Path: "rules.yml", Data: &wire.Bytes{Data: []byte(ruleDocs)}}}, Have: []wire.Result{}},
		For: wire.ForRun, Target: "source", Round: 0, Fixtures: []string{"src/app.js"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(g)
	for _, want := range []string{`"--rule"`, `/rules.yml"`, `/src/app.js"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("the run plan %s lacks %s", b, want)
		}
	}
	if strings.Contains(string(b), "sgconfig") {
		t.Errorf("the run plan %s names sgconfig.yml", b)
	}
}

// TestManifestIsTheSchemasShape holds plugin.yaml to the manifest schema's top level.
func TestManifestIsTheSchemasShape(t *testing.T) {
	data, err := os.ReadFile("1.2.0/plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string       `json:"required"`
		Properties map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(contract.Manifest(), &schema); err != nil {
		t.Fatal(err)
	}
	for _, k := range schema.Required {
		if _, ok := m[k]; !ok {
			t.Errorf("plugin.yaml has no %s", k)
		}
	}
	for k := range m {
		if _, ok := schema.Properties[k]; !ok {
			t.Errorf("plugin.yaml has the key %s, which the manifest schema does not know", k)
		}
	}
}
