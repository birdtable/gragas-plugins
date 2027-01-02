package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// building is the build of the recorded bundle with this project.json.
func building(t *testing.T, ownText string) (wire.BuildResponse, error) {
	t.Helper()
	files := []wire.File{}
	if ownText != "" {
		files = append(files, wire.File{Path: "project.json", Data: wire.Bytes{Data: []byte(ownText)}})
	}
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "files", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}}, Files: []string{}, Exempt: []string{}}
	return Knip{}.Build(wire.BuildRequest{ToolVersion: "6.56.0", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}}, Own: files,
		LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/knip"})
}

func built(t *testing.T, ownText, name string) string {
	t.Helper()
	out, err := building(t, ownText)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range out.Files {
		if f.Path == name {
			return f.Text
		}
	}
	t.Fatalf("no %s in %+v", name, out.Files)
	return ""
}

// TestTheProductionRunIsAskedInProjectJSON holds that the line turns the second run on, that it is no key of knip's
// config, and that a project without it gets the config it got before.
func TestTheProductionRunIsAskedInProjectJSON(t *testing.T) {
	for own, asked := range map[string]string{"": "false", `{"production":false}`: "false", `{"production":true}`: "true"} {
		if got := built(t, own, scriptName); !strings.Contains(got, "\nconst PRODUCTION = "+asked+"\n") || !isScript(got) {
			t.Errorf("%q: the script does not say %s", own, asked)
		}
		base := ""
		if own != "" {
			base = "{}"
		}
		if got := built(t, own, builtName); got != built(t, base, builtName) {
			t.Errorf("%q: knip.json is %s", own, got)
		}
	}
}

// TestTheProductionRunNeedsMarkedPatterns: knip leaves a pattern without a trailing ! out of production mode, so a
// project that writes patterns and marks none would have nothing read and end green.
func TestTheProductionRunNeedsMarkedPatterns(t *testing.T) {
	for name, c := range map[string]struct{ own, why string }{
		"nothing written":        {`{"production":true}`, ""},
		"both marked":            {`{"production":true,"entry":["a.ts!"],"project":["src/**!","src/**/*.test.ts"]}`, ""},
		"one string":             {`{"production":true,"entry":"a.ts!"}`, ""},
		"entry unmarked":         {`{"production":true,"entry":["a.ts"],"project":["src/**!"]}`, `"entry"`},
		"project unmarked":       {`{"production":true,"entry":["a.ts!"],"project":["src/**"]}`, `"project"`},
		"an empty list":          {`{"production":true,"entry":[]}`, `"entry"`},
		"only a negated mark":    {`{"production":true,"entry":["a.ts","!src/x!"]}`, `"entry"`},
		"a workspace's unmarked": {`{"production":true,"workspaces":{"web":{"project":["src/**"]}}}`, `"workspaces.web.project"`},
		"not true or false":      {`{"production":"yes"}`, "true or false"},
		"not asked for":          {`{"entry":["a.ts"],"project":["src/**"]}`, ""},
	} {
		_, err := building(t, c.own)
		switch {
		case c.why == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.why != "" && (err == nil || !strings.Contains(err.Error(), c.why)):
			t.Errorf("%s: want a refusal naming %s, got %v", name, c.why, err)
		}
	}
}

// TestCompareReadsAnOwnFileThatAsksForTheProductionRun: the line adds a run, so it is no line of the answer and does
// not leave the file unread.
func TestCompareReadsAnOwnFileThatAsksForTheProductionRun(t *testing.T) {
	got, err := Knip{}.Compare(wire.CompareRequest{ToolVersion: "6.56.0", Packages: []wire.BuildPackage{}, Built: []wire.File{},
		Own: []wire.File{{Path: "project.json", Data: wire.Bytes{Data: []byte("{\n\"production\": true,\n\"rules\": {\"files\": \"error\"}\n}")}}}, Results: []wire.Result{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Unread) != 0 || len(got.Lines) != 1 || got.Lines[0].Line != 3 {
		t.Errorf("unread %+v, lines %+v", got.Unread, got.Lines)
	}
}

// TestTheScriptIsNoConfigOfKnips: gragas hands every built file over as config, the script among them.
func TestTheScriptIsNoConfigOfKnips(t *testing.T) {
	for _, production := range []bool{false, true} {
		cfg := []wire.Config{conf("knip.json", "{}"), conf(".gragas/presets/knip/run.mjs", started(production))}
		if _, err := (Knip{}).Entries(wire.EntriesRequest{Gathered: gathered(cfg, ran(0, clean, "", false)), Target: "source"}); err != nil {
			t.Errorf("entries: %v", err)
		}
		if _, err := (Knip{}).Plan(wire.PlanRequest{Gathered: gathered(cfg), For: wire.ForRun, Target: "source", Fixtures: []string{"a.ts"}}); err != nil {
			t.Errorf("plan: %v", err)
		}
		if _, err := (Knip{}).Findings(wire.FindingsRequest{Gathered: gathered(cfg, ran(0, clean, "", false)), Fixtures: []string{"package.json"}}); err != nil {
			t.Errorf("findings: %v", err)
		}
	}
	changed := []wire.Config{conf("knip.json", "{}"), conf("run.mjs", strings.Replace(started(true), "failed = true", "failed = false", 1))}
	if _, err := (Knip{}).Entries(wire.EntriesRequest{Gathered: gathered(changed, ran(0, clean, "", false)), Target: "source"}); err == nil {
		t.Error("a changed script is taken")
	}
}
