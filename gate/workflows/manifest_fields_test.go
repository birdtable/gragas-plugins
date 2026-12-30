package workflows

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// isHarness reports whether the manifest says "kind": "harness", as gragas reads it.
func isHarness(data []byte) bool {
	var m struct {
		Kind any `json:"kind"`
	}
	return json.Unmarshal(data, &m) == nil && m.Kind == "harness"
}

// manifestProblems names each manifest of the tree that does not state config_loads_code as true or false.
// A manifest that does not parse is a problem too: what it states cannot be read.
// The field here is the manifest's: whether a config the plugin hands to its tool can load code, which sets the level
// gragas reads that config at. An adapter.yaml has a field of the same name that means less: whether the tool loads
// linters its config names, for the custom-linter check of a JSON or YAML config. Neither stands for the other.
func manifestProblems(fsys fs.FS) (problems []string, held int) {
	files, err := fs.Glob(fsys, "plugins/*/*/plugin.json")
	if err != nil {
		return []string{err.Error()}, 0
	}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", f, err))
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(data, &m); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", f, err))
			continue
		}
		// A harness manifest is held by plugin test (gate/plugins.sh). Every other kind is held to a tool's rules.
		if isHarness(data) {
			held++
			continue
		}
		// 4 is the contract of the pinned gragas; a bundle still on 3 is not moved yet (gate/plugins.sh lists it)
		if m["contract"] != float64(4) && m["contract"] != float64(3) {
			problems = append(problems, f+" is on neither plugin contract 4 nor contract 3, which is not moved yet")
			continue
		}
		held++
		if _, ok := m["config_loads_code"].(bool); !ok {
			problems = append(problems, f+" does not state config_loads_code as true or false")
		}
	}
	return problems, held
}

// TestEveryManifestStatesWhetherItsConfigLoadsCode: the field is stated, never left to what an engine reads into its
// absence. Planted failures: a manifest without the field and one that states it as a text are each a problem, and a
// manifest of another contract is a problem.
func TestEveryManifestStatesWhetherItsConfigLoadsCode(t *testing.T) {
	t.Parallel()
	problems, held := manifestProblems(os.DirFS(root))
	if held == 0 {
		t.Fatal("the tree holds no manifest")
	}
	if len(problems) != 0 {
		t.Errorf("%s", strings.Join(problems, "; "))
	}

	plant := fstest.MapFS{
		"plugins/absent/1.0.0/plugin.json": {Data: []byte(`{"contract": 3}`)},
		"plugins/moved/1.0.0/plugin.json":  {Data: []byte(`{"contract": 4, "config_loads_code": false}`)},
		"plugins/text/1.0.0/plugin.json":   {Data: []byte(`{"contract": 3, "config_loads_code": "false"}`)},
		"plugins/stated/1.0.0/plugin.json": {Data: []byte(`{"contract": 3, "config_loads_code": false}`)},
		"plugins/older/1.0.0/plugin.json":  {Data: []byte(`{"contract": 2}`)},
	}
	problems, held = manifestProblems(plant)
	if held != 4 || len(problems) != 3 || !strings.HasPrefix(problems[0], "plugins/absent/") || !strings.HasPrefix(problems[1], "plugins/older/") || !strings.HasPrefix(problems[2], "plugins/text/") {
		t.Errorf("the plants: got %d held and %v, want 4 held and a problem for absent, older and text", held, problems)
	}
}
