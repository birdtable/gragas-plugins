package main

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestWithNoRuleOnBuildAnswersTheShownFileAlone: a build that answers no file is a fault of the plugin, and gragas
// takes a built file as a rule in force.
func TestWithNoRuleOnBuildAnswersTheShownFileAlone(t *testing.T) {
	on := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "color-no-hex", Target: "source", Severity: wire.SeverityError,
		Value: wire.Value("true"), Rules: []string{"r.1"}}, Files: []string{}, Exempt: []string{}}
	off := on
	off.Off = true
	report := []wire.RuleLevel{{Rule: "r.1", Folders: []string{}, Level: wire.SetReport}}
	waits := []wire.RuleChange{{Rule: "r.1", Key: on.Key, Target: on.Target, Value: wire.Value("7"), Folders: []string{}}}
	type asked struct {
		entries []wire.BuildEntry
		level   []wire.RuleLevel
		shown   []wire.RuleChange
		// built: a config that switches the rule off is a file to load, and stands as before
		built bool
	}
	for name, c := range map[string]asked{
		"no entry":               {},
		"its entry off":          {entries: []wire.BuildEntry{off}, built: true},
		"a value waiting":        {shown: waits},
		"its one rule at report": {entries: []wire.BuildEntry{on}, level: report},
	} {
		t.Run(name, func(t *testing.T) {
			body := wire.BuildRequest{ToolVersion: "18.2.0", VersionFrom: "manifest", Mark: "made", Inputs: []wire.File{},
				Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: append([]wire.BuildEntry{}, c.entries...)}},
				Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: append([]wire.RuleLevel{}, c.level...),
				Changed: []wire.RuleChange{}, Shown: append([]wire.RuleChange{}, c.shown...), StandsAt: ".gragas/presets/stylelint"}
			raw, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			request, err := json.Marshal(wire.Request{Contract: 4, Features: []string{}, Op: "build", Body: raw})
			if err != nil {
				t.Fatal(err)
			}
			var got struct {
				OK wire.BuildResponse `json:"ok"`
			}
			response := answer(t, request)
			if err := json.Unmarshal(response, &got); err != nil {
				t.Fatal(err)
			}
			want, err := json.MarshalIndent(struct {
				Report []wire.RuleLevel  `json:"report"`
				Shown  []wire.RuleChange `json:"shown"`
			}{body.Level, body.Shown}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			files := got.OK.Files
			if c.built {
				if len(files) != 1 || files[0].Role != wire.RoleBuilt {
					t.Errorf("build answers %s; want the config that switches the rule off", response)
				}
				return
			}
			if len(files) != 1 || files[0].Path != shownName || files[0].Role != wire.RoleShown || files[0].Text != string(want)+"\n" || len(got.OK.Lines) != 0 {
				t.Errorf("build answers %s; want %s alone, holding %s", response, shownName, want)
			}
		})
	}
}
