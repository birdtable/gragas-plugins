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

// noList names the plugins that may leave code_configs out: each tool looks for config files by itself and runs what it
// finds, so an empty list would be wrong and no list is written for it. While the field is left out a plugin ships no
// preset, unless its row allows one. A row that allows one holds only while the manifest says config_loads_code true
// and names resolve_from: config_loads_code true has its config read at the sandboxed level, and resolve_from or the
// missing list keeps a proof from running at the isolated level unasked.
var noList = map[string]struct {
	reason string
	preset bool
}{
	"conftest": {reason: "it looks for config files by itself and runs what it finds beside them"},
	"knip":     {reason: "it loads the config files of the tools a package uses, too many names to list", preset: true},
}

// codeConfigsProblems names each manifest of the tree that does not state code_configs as a list of names.
func codeConfigsProblems(fsys fs.FS) (problems []string, held int) {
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
		var m struct {
			Contract    int             `json:"contract"`
			Name        string          `json:"name"`
			Provides    []string        `json:"provides"`
			Preset      json.RawMessage `json:"preset"`
			CodeConfigs json.RawMessage `json:"code_configs"`
			LoadsCode   bool            `json:"config_loads_code"`
			ResolveFrom string          `json:"resolve_from"`
		}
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
		if m.Contract != 4 && m.Contract != 3 {
			problems = append(problems, f+" is on neither plugin contract 4 nor contract 3, which is not moved yet")
			continue
		}
		held++
		row, excepted := noList[m.Name]
		if m.CodeConfigs == nil {
			switch {
			case !excepted:
				problems = append(problems, f+" does not state code_configs")
			case !row.preset && (m.Preset != nil || slices.Contains(m.Provides, "preset")):
				problems = append(problems, f+" has a preset and leaves code_configs out")
			case row.preset && (!m.LoadsCode || m.ResolveFrom == ""):
				problems = append(problems, f+" leaves code_configs out without config_loads_code true and a resolve_from: "+row.reason)
			}
			continue
		}
		var names []string
		if err := json.Unmarshal(m.CodeConfigs, &names); err != nil || names == nil {
			problems = append(problems, f+" does not state code_configs as a list of names")
			continue
		}
		if excepted && len(names) == 0 {
			problems = append(problems, f+" states an empty code_configs")
		}
	}
	return problems, held
}

// TestEveryManifestNamesTheConfigFilesItsToolRunsAsCode: every manifest states the list, empty or not, but
// those named above. Planted failures: the field left out, the field as something else than a list, an empty list for a
// named exception, a preset for one whose row allows none, each half of what a row with a preset holds by, and a name
// with no row that states both halves, and a manifest of another contract.
func TestEveryManifestNamesTheConfigFilesItsToolRunsAsCode(t *testing.T) {
	t.Parallel()
	problems, held := codeConfigsProblems(os.DirFS(root))
	if held == 0 {
		t.Fatal("the tree holds no manifest")
	}
	if len(problems) != 0 {
		t.Errorf("%s", strings.Join(problems, "; "))
	}

	red := map[string]string{
		"absent":       `{"contract": 3, "name": "other"}`,
		"text":         `{"contract": 3, "name": "other", "code_configs": "x.js"}`,
		"null":         `{"contract": 3, "name": "other", "code_configs": null}`,
		"empty-except": `{"contract": 3, "name": "conftest", "code_configs": []}`,
		"preset":       `{"contract": 3, "name": "conftest", "preset": {}}`,
		"provides":     `{"contract": 3, "name": "conftest", "provides": ["preset"]}`,

		"knip-loads-unsaid":  `{"contract": 3, "name": "knip", "resolve_from": "node_modules", "preset": {}}`,
		"knip-loads-false":   `{"contract": 3, "name": "knip", "config_loads_code": false, "resolve_from": "node_modules", "preset": {}}`,
		"knip-no-resolve":    `{"contract": 3, "name": "knip", "config_loads_code": true, "preset": {}}`,
		"knip-empty-resolve": `{"contract": 3, "name": "knip", "config_loads_code": true, "resolve_from": "", "preset": {}}`,
		"knip-empty-list":    `{"contract": 3, "name": "knip", "config_loads_code": true, "resolve_from": "node_modules", "code_configs": []}`,
		"older":              `{"contract": 2, "name": "other"}`,
		"third-name":         `{"contract": 3, "name": "other", "config_loads_code": true, "resolve_from": "node_modules", "preset": {}}`,
	}
	green := map[string]string{
		"empty":  `{"contract": 3, "name": "other", "code_configs": []}`,
		"listed": `{"contract": 3, "name": "other", "code_configs": ["x.js"]}`,
		"except": `{"contract": 3, "name": "conftest"}`,
		"knip":   `{"contract": 3, "name": "knip", "config_loads_code": true, "resolve_from": "node_modules", "preset": {}, "provides": ["preset"]}`,
	}
	for name, manifest := range red {
		got, _ := codeConfigsProblems(fstest.MapFS{"plugins/p/1.0.0/plugin.json": {Data: []byte(manifest)}})
		if len(got) != 1 {
			t.Errorf("the plant %s: got %v, want one problem", name, got)
		}
	}
	for name, manifest := range green {
		got, _ := codeConfigsProblems(fstest.MapFS{"plugins/p/1.0.0/plugin.json": {Data: []byte(manifest)}})
		if len(got) != 0 {
			t.Errorf("the plant %s: got %v, want no problem", name, got)
		}
	}
}
