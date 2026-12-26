package workflows

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// treeModules is the folder of each Go module the repository holds where a module is found by its place: gate/<name>
// and plugins/<name>, each with a go.mod. A plugin is a folder of plugins/ and is listed nowhere else by hand
// but in go.work's use block: test.yml, nightly.yml and release.yml take their modules from it by modules-from and
// keep no list. modulesProblems holds that one list to this tree.
func treeModules(fsys fs.FS) []string {
	var out []string
	for _, g := range []string{"gate/*/go.mod", "plugins/*/go.mod"} {
		m, _ := fs.Glob(fsys, g)
		for _, f := range m {
			out = append(out, path.Dir(f))
		}
	}
	slices.Sort(out)
	return out
}

// modulesProblems is what is wrong with a list of module folders that must be the tree's: each module of the tree the
// list lacks, and each folder of the list that holds no module, each by name.
func modulesProblems(where string, listed, tree []string) []string {
	var out []string
	for _, m := range tree {
		if !slices.Contains(listed, m) {
			out = append(out, fmt.Sprintf("%s does not list %s, a module of the tree", where, m))
		}
	}
	for _, m := range listed {
		if !slices.Contains(tree, m) {
			out = append(out, fmt.Sprintf("%s lists %s, which is no module of those it must list", where, m))
		}
	}
	return out
}

// unmovedModules is the plugin folders not moved yet, as gate/go-work.sh reads them: the one place that says which.
func unmovedModules(t *testing.T) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "gate/go-work.sh", "unmoved", ".")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("gate/go-work.sh unmoved: %v", err)
	}
	return strings.Fields(string(out))
}

// TestEveryModuleOfTheTreeIsListedWhereAGlobIsNotTaken: go.work's use block, which every workflow reads its modules
// from, names exactly the modules found by gate/*/go.mod and plugins/*/go.mod but the plugins not moved yet
// (gate/go-work.sh), so a plugin folder added to the tree is red until it is listed, and the red names it. Risk: a plugin whose tests no workflow runs, or a list that names a folder
// that is gone. Planted failures: a fixture plugin in the tree, and a listed module that is not in it, are each judged unsound.
func TestEveryModuleOfTheTreeIsListedWhereAGlobIsNotTaken(t *testing.T) {
	t.Parallel()
	tree := treeModules(os.DirFS(root))
	if len(tree) == 0 {
		t.Fatal("the tree holds no module")
	}
	unmoved := unmovedModules(t)
	inWork := slices.DeleteFunc(slices.Clone(tree), func(m string) bool { return slices.Contains(unmoved, m) })
	if p := modulesProblems("go.work", goWorkModules(t), inWork); len(p) != 0 {
		t.Errorf("%s", strings.Join(p, "; "))
	}

	// The plants: the tree with a fixture plugin the lists lack, and the tree without a module they list.
	plant := fstest.MapFS{"plugins/fixture/go.mod": {Data: []byte("module fixture\n")}}
	for _, m := range tree {
		plant[m+"/go.mod"] = &fstest.MapFile{Data: []byte("module x\n")}
	}
	p := modulesProblems("modules", tree, treeModules(plant))
	if len(p) != 1 || !strings.Contains(p[0], "plugins/fixture") {
		t.Errorf("a fixture plugin the lists lack: got %v, want one problem naming plugins/fixture", p)
	}
	delete(plant, "plugins/fixture/go.mod")
	delete(plant, tree[0]+"/go.mod")
	p = modulesProblems("modules", tree, treeModules(plant))
	if len(p) != 1 || !strings.Contains(p[0], tree[0]) {
		t.Errorf("a listed module the tree lacks: got %v, want one problem naming %s", p, tree[0])
	}
}

// readmeProblems names each plugin folder of the tree (a plugins/<name> with a go.mod) that holds no README.md.
func readmeProblems(fsys fs.FS) []string {
	var out []string
	for _, m := range treeModules(fsys) {
		if !strings.HasPrefix(m, "plugins/") {
			continue
		}
		if _, err := fs.Stat(fsys, m+"/README.md"); err != nil {
			out = append(out, m+" has no README.md")
		}
	}
	return out
}

// TestEveryPluginHasOneReadme: each plugin folder found by its go.mod holds a README.md, so a plugin added to the tree
// names itself red until it says what is particular to it. Risk: a plugin whose page is missing, or kept in
// plugins/README.md. Planted failure: a fixture plugin with a go.mod and no README.md is judged unsound, naming it.
func TestEveryPluginHasOneReadme(t *testing.T) {
	t.Parallel()
	if p := readmeProblems(os.DirFS(root)); len(p) != 0 {
		t.Errorf("%s", strings.Join(p, "; "))
	}
	plant := fstest.MapFS{
		"plugins/fixture/go.mod":  {Data: []byte("module fixture\n")},
		"plugins/other/go.mod":    {Data: []byte("module other\n")},
		"plugins/other/README.md": {Data: []byte("# other\n")},
	}
	p := readmeProblems(plant)
	if len(p) != 1 || !strings.Contains(p[0], "plugins/fixture") {
		t.Errorf("a fixture plugin with no README.md: got %v, want one problem naming plugins/fixture", p)
	}
}
