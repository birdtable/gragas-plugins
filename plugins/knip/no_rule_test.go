package main

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestWithNoRuleOnBuildStillAnswersTheBuiltFile: the plugin writes its two built files whatever is on, so it never answers
// no file, which would be a fault. The request is a recorded one, with no entry and with its first entry off.
func TestWithNoRuleOnBuildStillAnswersTheBuiltFile(t *testing.T) {
	recorded, err := os.ReadFile("4.0.0/testdata/cases/30-build/request.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, off := range map[string]bool{"no entry": false, "its one entry off": true} {
		t.Run(name, func(t *testing.T) {
			var request wire.Request
			if err := json.Unmarshal(recorded, &request); err != nil {
				t.Fatal(err)
			}
			var body wire.BuildRequest
			if err := json.Unmarshal(request.Body, &body); err != nil {
				t.Fatal(err)
			}
			var entries []wire.BuildEntry
			for _, p := range body.Packages {
				entries = append(entries, p.Entries...)
			}
			if len(entries) == 0 || len(body.Packages) == 0 {
				t.Fatal("the recorded request holds no entry")
			}
			for i := range body.Packages {
				body.Packages[i].Entries = []wire.BuildEntry{}
			}
			if off {
				one := entries[0]
				one.Off, one.Severity, one.Value, one.Options = true, "", nil, nil
				body.Packages[0].Entries = []wire.BuildEntry{one}
			}
			body.Level, body.Changed, body.Shown = []wire.RuleLevel{}, []wire.RuleChange{}, []wire.RuleChange{}
			if request.Body, err = json.Marshal(body); err != nil {
				t.Fatal(err)
			}
			sent, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			response := plugintest.Answer(t, New, sent)
			var got struct {
				OK *wire.BuildResponse `json:"ok"`
			}
			if err := json.Unmarshal(response, &got); err != nil {
				t.Fatal(err)
			}
			if got.OK == nil || len(got.OK.Files) != 2 || got.OK.Files[0].Role != wire.RoleBuilt || got.OK.Files[0].Path != "knip.json" ||
				got.OK.Files[1].Role != wire.RoleBuilt || got.OK.Files[1].Path != "run.mjs" {
				t.Errorf("build answers %.600s; want knip.json and run.mjs alone", response)
			}
		})
	}
}
