package workflows

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// unnamedBin are the released bundles whose script_at names no bin of their package. The list only shrinks.
var unnamedBin = []string{"plugins/html-validate/3.0.0/manifest.json"}

// scriptAtProblems names each program of a manifest whose script_at is not a pointer to the bin entry of its package's
// package.json: "/bin/<name>", or "/bin" where bin is one string. A file name there points at nothing. Where the tool's
// lock is in the tree, <name> is one of the bin names it gives the package, and "/bin" stands only where the lock gives
// it one bin under its own name: npm's lock writes a one-string bin so. The lock cannot tell the two forms apart there.
// unlocked are the manifests no lock holds, held to the form alone.
func scriptAtProblems(fsys fs.FS) (problems, unlocked []string, held int) {
	files, err := fs.Glob(fsys, "plugins/*/*/manifest.json")
	if err != nil {
		return []string{err.Error()}, nil, 0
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
			dir := strings.TrimSuffix(p.Manifest, "/package.json")
			bins, err := lockedBins(fsys, strings.Split(f, "/")[1], dir)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %v", f, err))
				continue
			}
			if bins == nil {
				unlocked = append(unlocked, f)
				continue
			}
			named := slices.Contains(bins, name)
			if !below {
				named = slices.Equal(bins, []string{path.Base(dir)})
			}
			if !named && !slices.Contains(unnamedBin, f) {
				problems = append(problems, fmt.Sprintf("%s has script_at %q, and the package's bins are %v", f, *p.ScriptAt, bins))
			}
		}
	}
	return problems, unlocked, held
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
// failures: a file name, a path below the package, an empty name, a deeper pointer, a name the lock does not give
// the package, and "/bin" where the lock gives it another name or two bins are each a problem.
func TestEveryManifestPointsItsScriptAtABinEntry(t *testing.T) {
	t.Parallel()
	problems, unlocked, held := scriptAtProblems(os.DirFS(root))
	if len(unlocked) != 0 {
		t.Logf("no lock holds these, so their bin names are not checked: %s", strings.Join(unlocked, ", "))
	}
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
	for name, c := range map[string]struct{ at, bins string }{
		"g-named":   {"/bin/x", `{"x": "x.mjs"}`},
		"h-unnamed": {"/bin/x.mjs", `{"x": "x.mjs"}`},
		"i-string":  {"/bin", `{"x": "x.mjs"}`},
		"j-other":   {"/bin", `{"y": "y.mjs"}`},
		"k-two":     {"/bin", `{"x": "x.mjs", "y": "y.mjs"}`},
	} {
		plant["plugins/"+name+"/1.0.0/manifest.json"] = &fstest.MapFile{Data: []byte(
			`{"programs": [{"manifest": "node_modules/@s/x/package.json", "script_at": "` + c.at + `"}]}`)}
		plant["tools/"+name+"/package-lock.json"] = &fstest.MapFile{Data: []byte(
			`{"packages": {"node_modules/@s/x": {"bin": ` + c.bins + `}}}`)}
	}
	problems, unlocked, held = scriptAtProblems(plant)
	named := make([]string, 0, len(problems))
	for _, p := range problems {
		named = append(named, strings.Split(p, "/")[1])
	}
	want := []string{"a-file", "b-path", "c-empty", "d-deeper", "h-unnamed", "j-other", "k-two"}
	if held != 11 || len(unlocked) != 2 || !slices.Equal(named, want) {
		t.Errorf("the plants: got %d held, %d unlocked and %v, want 11, 2 and a problem for %v", held, len(unlocked), problems, want)
	}
	for _, f := range unnamedBin {
		if _, err := os.Stat(root + "/" + f); err != nil {
			t.Errorf("unnamedBin names %s, which is not in the tree: %v", f, err)
		}
	}
}
