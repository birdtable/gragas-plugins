package main

import (
	"encoding/json"
	"fmt"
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

// rulebookMajor is the major of the rulebook this bundle is for. The analyzers are a module of that rulebook's
// repository, tagged with its release, so the module's path ends in it.
const rulebookMajor = 3

// TestInstallAnswer holds the install line the manifest prints: `go get -tool` of the analyzers' module at the pin's
// version, into tools/go.mod, and no other word. Risk: an install that names a version the pin does not, or that runs `go install` (a binary outside
// the project's tools/go.mod, which the plan reads).
func TestInstallAnswer(t *testing.T) {
	wiring, _ := manifest(t)["wiring"].(map[string]any)
	want := []any{"go", "get", "-modfile=tools/go.mod", "-tool",
		fmt.Sprintf("github.com/birdtable/rulebook/checkers/go-analyzers/v%d@v{version}", rulebookMajor)}
	if !reflect.DeepEqual(wiring["install"], want) {
		t.Fatalf("plugin.json install is %v, want %v", wiring["install"], want)
	}
}

// TestNothingToPlaceNothingToExtend holds the delivery answer: the analyzers are code, so the delivery is "none" and the
// manifest extends nothing, places nothing and names no setting.
func TestNothingToPlaceNothingToExtend(t *testing.T) {
	m := manifest(t)
	if m["delivery"] != "none" || m["extends"] != false {
		t.Errorf("delivery is %v and extends %v, want none and false", m["delivery"], m["extends"])
	}
	for _, k := range []string{"place", "setting", "preset", "resolve_from", "locate", "merge"} {
		if _, ok := m[k]; ok {
			t.Errorf("plugin.json holds %s: the analyzers have nothing to place", k)
		}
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
