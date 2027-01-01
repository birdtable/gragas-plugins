package main

import (
	"slices"
	"testing"
)

// TestManifestRunsAPackagesOwnConfig: the run line reads the root's tsconfig.json alone, so gragas prints one more line
// for each package that has its own, with {config} once.
func TestManifestRunsAPackagesOwnConfig(t *testing.T) {
	m := manifest(t)
	wiring, _ := m["wiring"].(map[string]any)
	needs, _ := m["needs"].([]any)
	if wiring["run_line_config"] != "node_modules/.bin/tsc --noEmit -p {config}" || !slices.Contains(needs, any("run-line-config")) {
		t.Errorf("wiring.run_line_config is %v and needs is %v", wiring["run_line_config"], needs)
	}
}
