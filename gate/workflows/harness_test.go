package workflows

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// harnessKeys are the root keys of a harness manifest (contracts 3 and 4 alike), sorted: each is required and there is no other,
// so none of a tool's fields (provides, programs, preset, config_loads_code, code_configs) stands in one.
var harnessKeys = []string{"contract", "harness", "kind", "name", "needs", "version", "wasm"}

// harnessNamed reads gate/harness-plugins, as gate/plugin-road.sh does: the first word of each line that is no comment.
func harnessNamed() ([]string, error) {
	data, err := os.ReadFile(root + "/gate/harness-plugins")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(data), "\n") {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			names = append(names, f[0])
		}
	}
	return names, nil
}

// harnessManifest judges the manifest at file (plugins/<name>/<version>/plugin.json) by its kind. notTool says the
// rules of a tool's manifest are not asked of it: it is a harness's, held here to its own schema's keys, or of a kind
// no one knows. A manifest with no kind, or "tool", stays under the tool's rules. The kind and gate/harness-plugins
// must agree both ways.
func harnessManifest(file string, data []byte) (notTool bool, problems []string) {
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return false, nil // the caller reports it
	}
	named, err := harnessNamed()
	if err != nil {
		return false, []string{err.Error()}
	}
	parts := strings.Split(file, "/")
	listed := len(parts) > 1 && slices.Contains(named, parts[1])
	kind, stated := m["kind"]
	switch {
	case kind == "harness":
		if !listed {
			problems = append(problems, file+" says it is a harness plugin, and gate/harness-plugins does not name it")
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if !slices.Equal(keys, harnessKeys) {
			problems = append(problems, fmt.Sprintf("%s: a harness manifest holds %v, and this one %v", file, harnessKeys, keys))
		}
		return true, problems
	case stated && kind != "tool":
		return true, []string{fmt.Sprintf("%s has the kind %v, neither tool nor harness", file, kind)}
	case listed:
		return false, []string{file + ` is named by gate/harness-plugins and does not say "kind": "harness"`}
	}
	return false, nil
}

// TestEveryManifestIsOfAKnownKind: the tree holds no problem, and each planted manifest is one, red with its name in
// both of the manifest checks.
func TestEveryManifestIsOfAKnownKind(t *testing.T) {
	t.Parallel()
	files, err := fs.Glob(os.DirFS(root), "plugins/*/*/plugin.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no manifest: %v", err)
	}
	for _, f := range files {
		data, err := fs.ReadFile(os.DirFS(root), f)
		if err != nil {
			t.Fatal(err)
		}
		if _, problems := harnessManifest(f, data); len(problems) != 0 {
			t.Errorf("%s", strings.Join(problems, "; "))
		}
	}

	const whole = `"contract": 3, "needs": [], "name": "n", "version": "1.0.0", "harness": {}, "wasm": "w"`
	for name, plant := range map[string]struct{ plugin, manifest string }{
		"a tool's field":         {"claude-code", `{"kind": "harness", "config_loads_code": false, ` + whole + `}`},
		"a field left out":       {"claude-code", `{"kind": "harness", "contract": 3}`},
		"an unknown kind":        {"p", `{"kind": "other", ` + whole + `}`},
		"a kind of no text":      {"p", `{"kind": 1, ` + whole + `}`},
		"a tool that says so":    {"eslint", `{"kind": "harness", ` + whole + `}`},
		"a listed name, a tool":  {"claude-code", `{"kind": "tool", "contract": 3, "config_loads_code": false, "code_configs": []}`},
		"a listed name, no kind": {"claude-code", `{"contract": 3, "config_loads_code": false, "code_configs": []}`},
	} {
		file := "plugins/" + plant.plugin + "/1.0.0/plugin.json"
		tree := fstest.MapFS{file: {Data: []byte(plant.manifest)}}
		fields, _ := manifestProblems(tree)
		configs, _ := codeConfigsProblems(tree)
		for check, got := range map[string][]string{"config_loads_code": fields, "code_configs": configs} {
			if !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, file) }) {
				t.Errorf("%s, in the check of %s: got %v, want a problem naming %s", name, check, got, file)
			}
		}
	}
}
