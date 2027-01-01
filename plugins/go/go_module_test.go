package main

import (
	"slices"
	"testing"
)

// TestManifestSaysTheToolNeedsAModule: the run line ends on ./..., which go answers only inside a module, so gragas
// asks for no line and no CI step where there is no go.mod, and says why.
func TestManifestSaysTheToolNeedsAModule(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	needs, _ := m["needs"].([]any)
	if wiring["go_module"] != true || !slices.Contains(needs, any("go-module")) {
		t.Errorf("wiring.go_module is %v and needs is %v", wiring["go_module"], needs)
	}
}
