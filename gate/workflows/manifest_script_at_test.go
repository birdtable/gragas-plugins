package workflows

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// unnamedBin are the released bundles whose script_at names no bin of their package. The list only shrinks.
var unnamedBin = []string{"plugins/html-validate/3.0.0/manifest.json"}

// scriptAtProblems names each program of a manifest whose script_at is not a pointer to the bin entry of its package's
// package.json: "/bin/<name>", or "/bin" where bin is one string. A file name there points at nothing. Where the tool's
// lock is in the tree, <name> is one of the bin names it gives the package.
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
				Manifest string  `json:"manifest"`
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
				continue
			}
			bins, err := lockedBins(fsys, strings.Split(f, "/")[1], strings.TrimSuffix(p.Manifest, "/package.json"))
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", f, err))
				continue
			}
			if below && bins != nil && !slices.Contains(bins, name) && !slices.Contains(unnamedBin, f) {
				problems = append(problems, fmt.Sprintf("%s has script_at %q, and the package's bins are %v", f, *p.ScriptAt, bins))
			}
		}
	}
	return problems, held
}

// lockedBins are the bin names tools/<plugin>/package-lock.json gives the package at dir, nil where the tree holds no
// lock or the lock no such package.
func lockedBins(fsys fs.FS, plugin, dir string) ([]string, error) {
	data, err := fs.ReadFile(fsys, "tools/"+plugin+"/package-lock.json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct {
			Bin map[string]string `json:"bin"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, err
	}
	return slices.Sorted(maps.Keys(lock.Packages[dir].Bin)), nil
}

// TestEveryManifestPointsItsScriptAtABinEntry: script_at is a JSON pointer into the package's package.json. Planted
// failures: a file name, a path below the package, an empty name, a deeper pointer and a name the lock does not give
// the package are each a problem.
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
	for name, at := range map[string]string{"g-locked": "/bin/x", "h-unlocked": "/bin/x.mjs"} {
		plant["plugins/"+name+"/1.0.0/manifest.json"] = &fstest.MapFile{Data: []byte(
			`{"programs": [{"manifest": "node_modules/x/package.json", "script_at": "` + at + `"}]}`)}
		plant["tools/"+name+"/package-lock.json"] = &fstest.MapFile{Data: []byte(
			`{"packages": {"node_modules/x": {"bin": {"x": "bin/x.mjs"}}}}`)}
	}
	problems, held = scriptAtProblems(plant)
	named := make([]string, 0, len(problems))
	for _, p := range problems {
		named = append(named, strings.Split(p, "/")[1])
	}
	if want := []string{"a-file", "b-path", "c-empty", "d-deeper", "h-unlocked"}; held != 8 || !slices.Equal(named, want) {
		t.Errorf("the plants: got %d held and %v, want 8 held and a problem for %v", held, problems, want)
	}
	for _, f := range unnamedBin {
		if _, err := os.Stat(root + "/" + f); err != nil {
			t.Errorf("unnamedBin names %s, which is not in the tree: %v", f, err)
		}
	}
}
