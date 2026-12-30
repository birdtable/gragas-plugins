package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// bundle is the folder of the bundle this source builds, plugins/go/<bundle>/.
const bundle = "5.0.0"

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

// TestInstallAnswer holds the install line the manifest prints: `go get -tool` of the analyzers' command, the one
// package main of their module, at the pin's version, into tools/go.mod, and no other word. Risk: an install that names a version the pin does not, or that runs `go install` (a binary outside
// the project's tools/go.mod, which the plan reads).
func TestInstallAnswer(t *testing.T) {
	wiring, _ := manifest(t)["wiring"].(map[string]any)
	want := []any{"go", "get", "-modfile=tools/go.mod", "-tool",
		fmt.Sprintf("github.com/birdtable/rulebook/checkers/go-analyzers/v%d/cmd/go-analyzers@v{version}", rulebookMajor)}
	if !reflect.DeepEqual(wiring["install"], want) {
		t.Fatalf("plugin.json install is %v, want %v", wiring["install"], want)
	}
}

// TestOneFileIsPlacedAndNothingExtended: the analyzers are code, so nothing is extended, and the one file placed is
// what runs and with what flags. Risk: the plan reads a file at another place than the engine puts it.
func TestOneFileIsPlacedAndNothingExtended(t *testing.T) {
	m := manifest(t)
	if m["delivery"] != "place" || m["extends"] != false {
		t.Errorf("delivery is %v and extends %v, want place and false", m["delivery"], m["extends"])
	}
	if provides, _ := m["provides"].([]any); !slices.Contains(provides, any("build")) {
		t.Errorf("provides %v, want build among them", provides)
	}
	if !reflect.DeepEqual(m["place"], []any{placed}) || placedAt != fmt.Sprintf(".gragas/presets/%s/%s", m["tool"], placed) {
		t.Errorf("places %v of tool %v; the plan reads %s", m["place"], m["tool"], placedAt)
	}
	want := map[string]any{"own": "project.json", "names": []any{placed, shownName}, "inputs": []any{}, "mark": false}
	if !reflect.DeepEqual(m["build"], want) {
		t.Errorf("build is %v, want %v", m["build"], want)
	}
	for _, k := range []string{"resolve_from", "locate", "merge"} {
		if _, ok := m[k]; ok {
			t.Errorf("plugin.json holds %s: there is nothing to extend", k)
		}
	}
}

// TestTheProjectRunsWithThePlacedFile: the run line and the setting hand the analyzers the placed file. Risk: a project
// runs every analyzer of the build, with no flag.
func TestTheProjectRunsWithThePlacedFile(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	if want := "go tool -modfile=tools/go.mod go-analyzers --config " + placedAt + " ./..."; wiring["run_line"] != want {
		t.Errorf("run_line is %v, want %s", wiring["run_line"], want)
	}
	if want := (map[string]any{"file": placed, "argv": []any{"--config", "{file}"}}); !reflect.DeepEqual(m["setting"], want) {
		t.Errorf("setting is %v, want %v", m["setting"], want)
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
