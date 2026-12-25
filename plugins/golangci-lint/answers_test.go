package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestGolangciLintAnswers holds what the manifest answers for golangci-lint: it cannot extend, so it places
// .golangci.yml and the setting is `run --config <the placed file>`; build writes JSON with no mark,
// since the project's own lines are its project.yml, merged into it and read back by compare. Risk: an extends flag with no
// import line, a setting that names a file nothing places, or a mark comment that the merge cannot read, or a manifest that keeps a member of
// an operation contract 4 has not.
func TestGolangciLintAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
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
		Preset any `json:"preset"`
		Merge  any `json:"merge"`
		Build  struct {
			Names  []string `json:"names"`
			Inputs []string `json:"inputs"`
			Mark   bool     `json:"mark"`
			Own    string   `json:"own"`
		} `json:"build"`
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
	if !reflect.DeepEqual(m.Place, []string{".golangci.yml"}) {
		t.Errorf("place is %v, want [.golangci.yml]", m.Place)
	}
	if m.Setting.File != ".golangci.yml" || !reflect.DeepEqual(m.Setting.Argv, []string{"run", "--config", "{file}"}) {
		t.Errorf("setting is %v, want run --config {file} over .golangci.yml", m.Setting)
	}
	if m.Preset != nil || m.Merge != nil {
		t.Errorf("preset is %v and merge %v: contract 4 has neither", m.Preset, m.Merge)
	}
	if b := m.Build; !reflect.DeepEqual(b.Names, []string{mergeFile, shownFile}) || !reflect.DeepEqual(b.Inputs, []string{settingsInput}) || b.Mark || b.Own != "project.yml" {
		t.Errorf("build is %v, want .golangci.yml and shown.yml from settings.yml and project.yml, with no mark", b)
	}
	want := []string{"go", "install", "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"}
	if !reflect.DeepEqual(m.Wiring.Install, want) {
		t.Errorf("install is %v, want %v", m.Wiring.Install, want)
	}
}
