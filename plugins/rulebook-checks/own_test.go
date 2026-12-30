package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A tool that cannot extend has a project's own lines in the file build.own names, and none are taken: what a
// project says of a check is in its pin. A build that is sent the file is refused, never answered without it.
func TestBuildTakesNoOwnLines(t *testing.T) {
	data, err := os.ReadFile("1.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Build struct {
			Own string `json:"own"`
		} `json:"build"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Build.Own != "project.json" {
		t.Fatalf("build.own is %q", manifest.Build.Own)
	}
	_, err = (Checks{}).Build(wire.BuildRequest{Own: []wire.File{{Path: ".gragas/presets/rulebook-checks/project.json"}}})
	if err == nil || !strings.Contains(err.Error(), "own: the pin names the places") || !strings.Contains(err.Error(), "delete project.json") {
		t.Fatalf("a build with the project's own file was not refused: %v", err)
	}
}
