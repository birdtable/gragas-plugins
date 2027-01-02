package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestWithNoRuleOnBuildStillAnswersTheBuiltFile: the plugin writes its built files whatever is on, the settings file and
// the reporter the manifest places, so it never answers no file, which would be a fault. The request is a recorded one, with no entry and with its first entry off.
func TestWithNoRuleOnBuildStillAnswersTheBuiltFile(t *testing.T) {
	recorded, err := os.ReadFile("4.0.0/testdata/cases/19-build/request.json")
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
			var built []string
			if got.OK != nil {
				for _, f := range got.OK.Files {
					if f.Role == wire.RoleBuilt {
						built = append(built, f.Path)
					}
				}
			}
			if want := []string{"gragas-reporter.mjs", "shared.cspell.jsonc"}; got.OK == nil || len(got.OK.Files) != len(want) || !slices.Equal(built, want) {
				t.Errorf("build answers %.600s; want the built files %v alone", response, want)
			}
		})
	}
}
