package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestGolangciLintAnswers holds what the manifest answers for golangci-lint: it cannot extend, so it places
// golangci.json and the setting is `run --config <the placed file>`; the preset is written as JSON with no mark
// and no input, since the project's own lines are its project.json, merged into it. Risk: an extends flag with no
// import line, a setting that names a file nothing places, or a mark comment that the merge cannot read.
func TestGolangciLintAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Delivery string   `json:"delivery"`
		Extends  bool     `json:"extends"`
		Place    []string `json:"place"`
		Setting  struct {
			File string   `json:"file"`
			Argv []string `json:"argv"`
		} `json:"setting"`
		Preset struct {
			Path   string   `json:"path"`
			Inputs []string `json:"inputs"`
			Mark   bool     `json:"mark"`
		} `json:"preset"`
		Merge struct {
			Project string `json:"project"`
			File    string `json:"file"`
		} `json:"merge"`
		Wiring struct {
			Install []string `json:"install"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Delivery != "place" || m.Extends {
		t.Errorf("delivery %q, extends %v: golangci-lint places its file and extends nothing", m.Delivery, m.Extends)
	}
	if !reflect.DeepEqual(m.Place, []string{"golangci.json"}) {
		t.Errorf("place is %v, want [golangci.json]", m.Place)
	}
	if m.Setting.File != "golangci.json" || !reflect.DeepEqual(m.Setting.Argv, []string{"run", "--config", "{file}"}) {
		t.Errorf("setting is %v, want run --config {file} over golangci.json", m.Setting)
	}
	if m.Merge.Project != "project.json" || m.Merge.File != "golangci.json" {
		t.Errorf("merge is %v, want the project's project.json merged into golangci.json", m.Merge)
	}
	if m.Preset.Path != "golangci.json" || !reflect.DeepEqual(m.Preset.Inputs, []string{"settings.json"}) || m.Preset.Mark {
		t.Errorf("preset is %v, want golangci.json with the input settings.json and no mark", m.Preset)
	}
	want := []string{"go", "install", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"}
	if !reflect.DeepEqual(m.Wiring.Install, want) {
		t.Errorf("install is %v, want %v", m.Wiring.Install, want)
	}
}
