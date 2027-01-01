package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// manifest is the bundle's plugin.json, read as JSON: what the manifest says is held by value, never by its spelling.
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

// TestTscAnswers holds what the manifest answers for tsc: it is delivered by "extend", no extends line stands in the
// manifest (build gives the line), the install is the tool's own, and the installed build is found in package.json through locate.
// Risk: a bundle whose delivery disagrees with extends.
func TestTscAnswers(t *testing.T) {
	m := manifest(t)
	want := map[string]any{
		"delivery": "extend",
		"extends":  true,
		// false: tsc loads no code from its config, and a config that names compiler plugins is refused.
		"config_loads_code": false,
		"wiring": map[string]any{
			"run_line":        "node_modules/.bin/tsc --noEmit",
			"run_line_shown":  "node_modules/.bin/tsc --noEmit @{shown}",
			"run_line_config": "node_modules/.bin/tsc --noEmit -p {config}",
			"install":         []any{"npm", "install", "--save-dev", "--save-exact", "typescript@6.0.3"},
		},
		"locate": map[string]any{"manifest": "package.json", "name": "/name", "version": "/version"},
	}
	for key, w := range want {
		if !reflect.DeepEqual(m[key], w) {
			t.Errorf("plugin.json %s is %v, want %v", key, m[key], w)
		}
	}
}
