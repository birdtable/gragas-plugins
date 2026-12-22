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

// scriptAtProblems names each program of a manifest whose script_at is not a pointer to the bin entry of its package's
// package.json: "/bin/<name>", or "/bin" where bin is one string. A file name there points at nothing.
func scriptAtProblems(fsys fs.FS) (problems []string, held int) {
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
			Programs []struct {
				ScriptAt *string `json:"script_at"`
			} `json:"programs"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", f, err))
			continue
		}
		for _, p := range m.Programs {
			if p.ScriptAt == nil {
				continue
			}
			held++
			name, below := strings.CutPrefix(*p.ScriptAt, "/bin/")
			if *p.ScriptAt != "/bin" && (!below || name == "" || strings.Contains(name, "/")) {
				problems = append(problems, fmt.Sprintf("%s has script_at %q, which is no bin entry", f, *p.ScriptAt))
			}
		}
	}
	return problems, held
}

// TestEveryManifestPointsItsScriptAtABinEntry: script_at is a JSON pointer into the package's package.json. Planted
// failures: a file name, a path below the package, an empty name and a deeper pointer are each a problem.
func TestEveryManifestPointsItsScriptAtABinEntry(t *testing.T) {
	t.Parallel()
	problems, held := scriptAtProblems(os.DirFS(root))
	if held == 0 {
		t.Fatal("the tree holds no manifest with a script_at")
	}
	if len(problems) != 0 {
		t.Errorf("%s", strings.Join(problems, "; "))
	}

	plant := fstest.MapFS{}
	for name, at := range map[string]string{
		"a-file": "/bin.mjs", "b-path": "/js/bin/x", "c-empty": "/bin/", "d-deeper": "/bin/x/y",
		"e-named": "/bin/x", "f-string": "/bin",
	} {
		plant["plugins/"+name+"/1.0.0/manifest.json"] = &fstest.MapFile{Data: []byte(`{"programs": [{"script_at": "` + at + `"}]}`)}
	}
	problems, held = scriptAtProblems(plant)
	named := make([]string, 0, len(problems))
	for _, p := range problems {
		named = append(named, strings.Split(p, "/")[1])
	}
	if want := []string{"a-file", "b-path", "c-empty", "d-deeper"}; held != 6 || !slices.Equal(named, want) {
		t.Errorf("the plants: got %d held and %v, want 6 held and a problem for %v", held, problems, want)
	}
}
