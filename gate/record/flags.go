package main

import (
	"encoding/json"
	"fmt"
	"slices"
)

// buildFlags is what the manifest's install line builds the tool with, so the answers recorded are the ones of
// the program a user installs. Two flags alone are taken, each compared whole with what the pin spells, so a
// branch puts no text of its own into the build. Anything else is refused.
func buildFlags(manifest []byte, pkg, version string) ([]string, error) {
	var m struct {
		Wiring struct {
			Install []string `json:"install"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	line := m.Wiring.Install
	if len(line) == 0 {
		return nil, nil
	}
	at := pkg + "@v" + version
	if len(line) < 3 || line[0] != "go" || line[1] != "install" || line[len(line)-1] != at {
		return nil, fmt.Errorf("manifest.json's install line is not go install of %s", at)
	}
	flags := line[2 : len(line)-1]
	allowed := []string{"-tags=gore2regex", "-ldflags=-X=" + pkg + "/version.Version=" + version}
	for i, f := range flags {
		if !slices.Contains(allowed, f) || slices.Contains(flags[:i], f) {
			return nil, fmt.Errorf("manifest.json's install line holds %q: the record job takes %q, each once", f, allowed)
		}
	}
	return flags, nil
}
