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

// noList is the one plugin that may leave code_configs out: the tool looks for config files by itself and runs what it
// finds beside them, so an empty list would be wrong and no list is written for it. While the field is left out it
// ships no preset.
const noList = "conftest"

// codeConfigsProblems names each contract 3 manifest of the tree that does not state code_configs as a list of names.
func codeConfigsProblems(fsys fs.FS) (problems []string, held int) {
	files, err := fs.Glob(fsys, "plugins/*/*/manifest.json")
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
		}
		if err := json.Unmarshal(data, &m); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", f, err))
			continue
		}
		if m.Contract != 3 {
			continue
		}
		held++
		if m.CodeConfigs == nil {
			switch {
			case m.Name != noList:
				problems = append(problems, f+" does not state code_configs")
			case m.Preset != nil || slices.Contains(m.Provides, "preset"):
				problems = append(problems, f+" has a preset and leaves code_configs out")
			}
			continue
		}
		var names []string
		if err := json.Unmarshal(m.CodeConfigs, &names); err != nil || names == nil {
			problems = append(problems, f+" does not state code_configs as a list of names")
			continue
		}
		if m.Name == noList && len(names) == 0 {
			problems = append(problems, f+" states an empty code_configs")
		}
	}
	return problems, held
}

// TestEveryManifestNamesTheConfigFilesItsToolRunsAsCode: every contract 3 manifest states the list, empty or not, but
// the one named above. Planted failures: the field left out, the field as something else than a list, an empty list for
// the named exception, and a preset for it while the field is left out.
func TestEveryManifestNamesTheConfigFilesItsToolRunsAsCode(t *testing.T) {
	t.Parallel()
	problems, held := codeConfigsProblems(os.DirFS(root))
	if held == 0 {
		t.Fatal("the tree holds no contract 3 manifest")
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
	}
	green := map[string]string{
		"empty":  `{"contract": 3, "name": "other", "code_configs": []}`,
		"listed": `{"contract": 3, "name": "other", "code_configs": ["x.js"]}`,
		"except": `{"contract": 3, "name": "conftest"}`,
		"older":  `{"contract": 2, "name": "other"}`,
	}
	for name, manifest := range red {
		got, _ := codeConfigsProblems(fstest.MapFS{"plugins/p/1.0.0/manifest.json": {Data: []byte(manifest)}})
		if len(got) != 1 {
			t.Errorf("the plant %s: got %v, want one problem", name, got)
		}
	}
	for name, manifest := range green {
		got, _ := codeConfigsProblems(fstest.MapFS{"plugins/p/1.0.0/manifest.json": {Data: []byte(manifest)}})
		if len(got) != 0 {
			t.Errorf("the plant %s: got %v, want no problem", name, got)
		}
	}
}
