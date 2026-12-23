package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// bundle is the folder of the bundle this source builds, plugins/go-vet/<bundle>/.
const bundle = "4.0.0"

func manifest(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// TestInstallAnswer holds the install line the manifest prints: `go get -tool` of the module at the pin's version, and
// no other word. Risk: an install that names a version the pin does not, or that runs `go install` (a binary outside
// the project's tools/go.mod, which the plan reads).
func TestInstallAnswer(t *testing.T) {
	wiring, _ := manifest(t)["wiring"].(map[string]any)
	want := []any{"go", "get", "-tool", "{source}@v{version}"}
	if !reflect.DeepEqual(wiring["install"], want) {
		t.Fatalf("plugin.json install is %v, want %v", wiring["install"], want)
	}
}

// TestTheDeliveryIsOnePlacedFile holds the delivery answer: the analyzers are code, so nothing is extended, and the
// one file placed, which the preset writes and the setting names, holds the build and its flags.
func TestTheDeliveryIsOnePlacedFile(t *testing.T) {
	m := manifest(t)
	if m["delivery"] != "place" || m["extends"] != false {
		t.Errorf("delivery is %v and extends %v, want place and false", m["delivery"], m["extends"])
	}
	setting, _ := m["setting"].(map[string]any)
	preset, _ := m["preset"].(map[string]any)
	if !reflect.DeepEqual(m["place"], []any{placed}) || setting["file"] != placed || preset["path"] != placed {
		t.Errorf("place %v, setting %v and preset %v, want each %s", m["place"], setting, preset, placed)
	}
	want := []any{"tool", "go-analyzers", "--config", "{file}", "./..."}
	if !reflect.DeepEqual(setting["argv"], want) {
		t.Errorf("the setting's words are %v, want %v", setting["argv"], want)
	}
}

// TestTheConfigLoadsCode holds config_loads_code to true: the tools/go.mod the plugin hands to go names the module
// that is built and run as the vet tool.
func TestTheConfigLoadsCode(t *testing.T) {
	if v := manifest(t)["config_loads_code"]; v != true {
		t.Errorf("plugin.json config_loads_code is %v, want true", v)
	}
}

// TestNoSuppressionComment holds that go vet has none: no waive in the manifest, so gragas waive prints no comment.
func TestNoSuppressionComment(t *testing.T) {
	m := manifest(t)
	if _, ok := m["waive"]; ok {
		t.Error("plugin.json holds a waive comment: go vet has no suppression comment to print")
	}
}

// TestToolVersionsAreTheGuards holds the manifest's range, the grant's and the guard's to one text.
func TestToolVersionsAreTheGuards(t *testing.T) {
	m := manifest(t)
	if m["tool_versions"] != toolVersions {
		t.Errorf("tool_versions is %v, the guard holds %s", m["tool_versions"], toolVersions)
	}
	programs, _ := m["programs"].([]any)
	if len(programs) != 1 {
		t.Fatalf("%d programs, want the one go", len(programs))
	}
	if g := programs[0].(map[string]any); g["id"] != m["tool"] || g["versions"] != toolVersions {
		t.Errorf("the grant %v is not the tool %v at %s", g, m["tool"], toolVersions)
	}
}

// TestTheFileThatNamesTheBuildIsACodeConfig holds code_configs to go.mod: the field takes a file's name alone, and the
// tools/go.mod the plugin hands to go names the module that is built and run.
func TestTheFileThatNamesTheBuildIsACodeConfig(t *testing.T) {
	if v := manifest(t)["code_configs"]; !reflect.DeepEqual(v, []any{"go.mod"}) {
		t.Errorf("plugin.json code_configs is %v, want [go.mod]", v)
	}
}
