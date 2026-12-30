package installs

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"testing"

	"github.com/Masterminds/semver/v3"
)

// gragas refuses to load a manifest of contract 4 that provides build where build.own does not go against extends: a
// tool that cannot extend has a project's own lines through the file build.own names, or in the configs the manifest
// names, which compare reads; and one that can has them in its own config. No schema says it, so it is held here, on the newest version of each plugin.
func TestBuildOwnGoesAgainstExtends(t *testing.T) {
	root := os.DirFS("../..")
	files, err := fs.Glob(root, "plugins/*/*/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	newest := map[string]*semver.Version{}
	for _, f := range files {
		v, err := semver.StrictNewVersion(path.Base(path.Dir(f)))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		name := path.Dir(path.Dir(f))
		if newest[name] == nil || v.GreaterThan(newest[name]) {
			newest[name] = v
		}
	}
	held := 0
	for _, name := range slices.Sorted(maps.Keys(newest)) {
		f := path.Join(name, newest[name].String(), "plugin.json")
		data, err := fs.ReadFile(root, f)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Contract int             `json:"contract"`
			Extends  bool            `json:"extends"`
			Provides []string        `json:"provides"`
			Config   json.RawMessage `json:"config"`
			Build    *struct {
				Own *string `json:"own"`
			} `json:"build"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if m.Contract != 4 || m.Build == nil {
			continue
		}
		held++
		if !m.Extends && m.Build.Own == nil && (m.Config == nil || !slices.Contains(m.Provides, "compare")) {
			t.Errorf("%s says extends false and has no build.own, and does not name its configs and provide compare", f)
		}
		if m.Extends && m.Build.Own != nil {
			t.Errorf("%s says extends true and has a build.own", f)
		}
	}
	if held == 0 {
		t.Fatal("no manifest of contract 4 with a build was held")
	}
}
