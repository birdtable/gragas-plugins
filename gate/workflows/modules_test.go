package workflows

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// treeGlobs find each Go module the repository holds by its place: gate/<name> and plugins/<name>, each with a go.mod.
var treeGlobs = []string{"gate/*/go.mod", "plugins/*/go.mod"}

const (
	// modulesJobID is the first job of test.yml and nightly.yml: it prints the tree's modules, so a plugin folder
	// needs no edit to either workflow, and the calls read the list as their modules.
	modulesJobID = "modules"
	modulesExpr  = "${{ needs.modules.outputs.list }}"
)

// modulesScript is the one step of that job: the module folders, as the JSON list go-lib.yml and go-nightly.yml read.
var modulesScript = "list=\"\"\nfor f in " + strings.Join(treeGlobs, " ") + "; do\n  list=\"$list${list:+, }\\\"${f%/go.mod}\\\"\"\ndone\necho \"list=[$list]\" >> \"$GITHUB_OUTPUT\"\n"

// modulesJobProblems is what is wrong with a workflow's computed module list: the modules job that must be the
// exact step above behind a pinned checkout, the job that calls the shared workflow needing it, and that call
// reading its output as its modules.
func modulesJobProblems(w callerWorkflow, callID string) []string {
	var out []string
	j, ok := w.Jobs[modulesJobID]
	if !ok {
		return []string{"there is no " + modulesJobID + " job printing the tree's modules"}
	}
	if j.Uses != "" || j.If != "" || j.COE != nil || len(j.Steps) != 2 {
		return append(out, "the modules job is not two steps, a checkout and the list, run on every run")
	}
	if !strings.HasPrefix(j.Steps[0].Uses, "actions/checkout@") || !pinnedUse.MatchString(j.Steps[0].Uses) {
		out = append(out, fmt.Sprintf("the modules job checks out with %q, not actions/checkout pinned by a full commit", j.Steps[0].Uses))
	}
	if j.Steps[0].With["persist-credentials"] != false {
		out = append(out, "the modules job's checkout leaves the token in the checkout: persist-credentials is not false")
	}
	if j.Steps[1].Run != modulesScript {
		out = append(out, fmt.Sprintf("the modules job runs %q, not the glob of %v", j.Steps[1].Run, treeGlobs))
	}
	c, ok := w.Jobs[callID]
	if !ok {
		return append(out, "there is no "+callID+" job")
	}
	if !slices.Contains(needsOf(c.Needs), modulesJobID) {
		out = append(out, "the "+callID+" job does not need the modules job")
	}
	if c.With["modules"] != modulesExpr {
		out = append(out, fmt.Sprintf("the %s job's modules is %v, not %s", callID, c.With["modules"], modulesExpr))
	}
	return out
}

// treeModules is the folder of each Go module found by treeGlobs. Only go.work's use block, which takes no glob, is
// listed by hand; modulesProblems holds it to this tree.
func treeModules(fsys fs.FS) []string {
	var out []string
	for _, g := range treeGlobs {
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
			out = append(out, fmt.Sprintf("%s lists %s, which holds no go.mod under gate/ or plugins/", where, m))
		}
	}
	return out
}

// TestEveryModuleOfTheTreeIsListedWhereAGlobIsNotTaken: test.yml's and nightly.yml's modules are computed by a first job
// from gate/*/go.mod and plugins/*/go.mod, so a plugin folder needs no edit to either; go.work's use block, which takes
// no glob, names exactly those modules, so a plugin folder added to the tree is red until it is listed there, and the red
// names it. Risk: a plugin whose tests no workflow runs, or a list that names a folder that is gone. Planted failures: a
// hand-written list, a glob that skips plugins, an unpinned checkout, a call that does not wait, no modules job, a fixture
// plugin in the tree and a listed module that is not in it, are each judged unsound.
func TestEveryModuleOfTheTreeIsListedWhereAGlobIsNotTaken(t *testing.T) {
	t.Parallel()
	tree := treeModules(os.DirFS(root))
	if len(tree) == 0 {
		t.Fatal("the tree holds no module")
	}
	for _, f := range []struct{ file, job string }{{testFile, "ci"}, {".github/workflows/nightly.yml", "nightly"}} {
		w, err := parseCaller(read(t, f.file))
		if err != nil {
			t.Fatalf("%s does not parse: %v", f.file, err)
		}
		if p := modulesJobProblems(w, f.job); len(p) != 0 {
			t.Errorf("%s: %s", f.file, strings.Join(p, "; "))
		}
		for _, pl := range []struct {
			name  string
			plant func(*callerWorkflow)
		}{
			{"a hand-written list", func(w *callerWorkflow) { w.Jobs[f.job].With["modules"] = `["gate/hooks"]` }},
			{"a glob that skips plugins", func(w *callerWorkflow) {
				w.Jobs[modulesJobID].Steps[1].Run = strings.Replace(modulesScript, " plugins/*/go.mod", "", 1)
			}},
			{"a checkout that keeps the token", func(w *callerWorkflow) { delete(w.Jobs[modulesJobID].Steps[0].With, "persist-credentials") }},
			{"a checkout by tag", func(w *callerWorkflow) { w.Jobs[modulesJobID].Steps[0].Uses = "actions/checkout@v4" }},
			{"a call that does not wait for the list", func(w *callerWorkflow) { w.Jobs[f.job].Needs = nil }},
			{"no modules job", func(w *callerWorkflow) { delete(w.Jobs, modulesJobID) }},
		} {
			pw, _ := parseCaller(read(t, f.file))
			pl.plant(&pw)
			if len(modulesJobProblems(pw, f.job)) == 0 {
				t.Errorf("%s, plant %q: judged sound", f.file, pl.name)
			}
		}
	}
	if p := modulesProblems("go.work", goWorkModules(t), tree); len(p) != 0 {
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
