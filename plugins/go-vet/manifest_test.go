package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// bundle is the folder of the bundle this source builds, plugins/go-vet/<bundle>/.
const bundle = "2.0.0"

func manifest(t *testing.T) (string, map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return string(data), m
}

// TestInstallAnswer holds the install line the manifest prints: `go get -tool` of the module at the pin's version, and
// no other word. Risk: an install that names a version the pin does not, or that runs `go install` (a binary outside
// the project's tools/go.mod, which the plan reads).
func TestInstallAnswer(t *testing.T) {
	text, _ := manifest(t)
	const want = "wiring:\n  install:\n    - go\n    - get\n    - -tool\n    - \"{source}@v{version}\"\n"
	if !strings.Contains(text, want) {
		t.Fatalf("plugin.yaml does not hold the install %q", want)
	}
}

// TestNothingToPlaceNothingToExtend holds the delivery answer: the analyzers are code, so the manifest extends nothing,
// places nothing and names no setting.
func TestNothingToPlaceNothingToExtend(t *testing.T) {
	_, m := manifest(t)
	if m["extends"] != false {
		t.Errorf("extends is %v, want false", m["extends"])
	}
	for _, k := range []string{"place", "setting", "preset", "resolve_from"} {
		if _, ok := m[k]; ok {
			t.Errorf("plugin.yaml holds %s: the analyzers have nothing to place", k)
		}
	}
}

// TestNoSuppressionComment holds that go vet has none: no waive in the manifest, so gragas waive prints no comment.
func TestNoSuppressionComment(t *testing.T) {
	_, m := manifest(t)
	if _, ok := m["waive"]; ok {
		t.Error("plugin.yaml holds a waive comment: go vet has no suppression comment to print")
	}
}

// TestToolVersionsAreTheGuards holds the manifest's range, the grant's and the guard's to one text.
func TestToolVersionsAreTheGuards(t *testing.T) {
	_, m := manifest(t)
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
