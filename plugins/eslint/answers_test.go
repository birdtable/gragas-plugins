package main

import (
	"reflect"
	"strings"
	"testing"
)

// TestEslintAnswers holds what the manifest answers for eslint: it extends the installed package's preset, says where
// the installed build and its version are, and prints the install line. Risk: a bundle whose wiring names another
// file, leaving the project's config extending nothing.
func TestEslintAnswers(t *testing.T) {
	m := manifest(t)
	if m["contract"] != float64(4) || m["kind"] != "tool" || m["version"] != "5.0.1" {
		t.Errorf("plugin.json is not eslint 5.0.1 of contract 4: %v %v %v", m["contract"], m["kind"], m["version"])
	}
	if m["extends"] != true || m["delivery"] != "extend" {
		t.Errorf("eslint extends the installed build: extends %v, delivery %v", m["extends"], m["delivery"])
	}
	if _, placed := m["place"]; placed {
		t.Errorf("eslint places nothing, and plugin.json holds place")
	}
	wiring, _ := m["wiring"].(map[string]any)
	if _, held := wiring["import"]; held {
		t.Errorf("the line a project adds is build's answer, and plugin.json holds wiring.import")
	}
	install, _ := wiring["install"].([]any)
	if len(install) < 6 || install[0] != "npm" || install[4] != "--legacy-peer-deps" || !strings.HasPrefix(install[5].(string), "eslint@10.16.0") {
		t.Errorf("the install line is not the npm install of eslint@10.16.0 with --legacy-peer-deps: %v", install)
	}
	wantLocate := map[string]any{"manifest": "package.json", "name": "/name", "version": "/version"}
	if !reflect.DeepEqual(m["locate"], wantLocate) {
		t.Errorf("the locator is %v, want %v", m["locate"], wantLocate)
	}
}
