package npmcheck

import (
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestEachPackageReadsItsOwnBuiltFile: the root and apps/web are built with different values, and each built file is
// read back as a project's would be: the plugin's plan, its command under the locked Stylelint, and entries of the
// print. Each package reads its own values, those of every file and those of some files.
func TestEachPackageReadsItsOwnBuiltFile(t *testing.T) {
	bin, home := stylelint(t)
	program := filepath.Join(t.TempDir(), "plugin.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	type own struct{ length, ids, files string }
	packages := map[string]own{
		"":         {length: `"short"`, ids: "0", files: "**/*.scss"},
		"apps/web": {length: `"long"`, ids: "1", files: "**/*.less"},
	}
	entry := func(key, value string, files []string) wire.BuildEntry {
		e := wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: wire.Value(value), Rules: []string{"r." + key}}
		return wire.BuildEntry{PresetEntry: e, Files: files, Exempt: []string{}}
	}
	// a build case's request, for all but its packages
	var request struct{ Body wire.BuildRequest }
	read(t, filepath.Join("..", "4.1.0", "testdata", "cases", "31-build", "request.json"), &request)
	req := request.Body
	req.Packages = nil
	for _, folder := range []string{"", "apps/web"} {
		p := packages[folder]
		req.Packages = append(req.Packages, wire.BuildPackage{Folder: folder, Tags: []string{}, Entries: []wire.BuildEntry{
			entry("color-hex-length", p.length, []string{}),
			entry("selector-max-id", p.ids, []string{p.files}),
			// a folder of the package, from the repository's root as build takes it
			entry("color-named", `"never"`, []string{path.Join(folder, "theme/**")}),
		}})
	}
	var built wire.BuildResponse
	ask(t, program, "build", req, &built)
	files := 0
	for _, f := range built.Files {
		if f.Role != wire.RoleBuilt {
			continue
		}
		files++
		want := packages[f.Folder]
		gathered := wire.Gathered{ToolVersion: recorded, Scratch: t.TempDir(), Have: []wire.Result{},
			Config: []wire.Config{{Path: f.Path, Data: &wire.Bytes{Data: []byte(f.Text)}}}}
		var plan wire.PlanResponse
		ask(t, program, "plan", wire.PlanRequest{Gathered: gathered, For: wire.ForConfig, Target: "source"}, &plan)
		if len(plan.Steps) != 1 || plan.Steps[0].Run == nil {
			t.Fatalf("%s: the config read is %+v", f.Path, plan.Steps)
		}
		step := plan.Steps[0].Run
		write(t, filepath.Join(gathered.Scratch, f.Path), f.Text)
		for _, placed := range step.Place {
			write(t, filepath.Join(gathered.Scratch, placed.Path), string(placed.Data.Data))
		}
		argv := []string{bin}
		for _, a := range step.Argv {
			argv = append(argv, strings.ReplaceAll(a, "{scratch}", gathered.Scratch))
		}
		exit, stdout, out := run(t, gathered.Scratch, home, "node", argv...)
		if exit != 0 {
			t.Fatalf("%s: %q exited %d:\n%s", f.Path, step.Argv, exit, out)
		}
		cut := false
		gathered.Have = []wire.Result{{Kind: wire.KindRun, Exit: &exit, Cut: &cut, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte{}}, Files: []wire.File{}}}
		got := map[string]wire.Entry{}
		var entries wire.EntriesResponse
		ask(t, program, "entries", wire.EntriesRequest{Gathered: gathered, Target: "source"}, &entries)
		for _, e := range entries.Entries {
			got[e.Key] = e
		}
		if e := got["color-hex-length"]; !e.On || !same(t, e.Value, []byte(want.length)) || len(e.Except) != 0 {
			t.Errorf("%s: color-hex-length is %+v, want %s in every file", f.Path, e, want.length)
		}
		e := got["selector-max-id"]
		if e.On || len(e.Except) != 1 || !slices.Equal(e.Except[0].Files, []string{want.files}) || !*e.Except[0].On || !same(t, e.Except[0].Value, []byte(want.ids)) {
			t.Errorf("%s: selector-max-id is %+v, want %s in %s alone", f.Path, e, want.ids, want.files)
		}
		// an exception's files count from the config's folder
		if e := got["color-named"]; e.On || len(e.Except) != 1 || !slices.Equal(e.Except[0].Files, []string{"theme/**"}) {
			t.Errorf("%s: color-named is %+v, want on in theme/** alone", f.Path, e)
		}
	}
	if files != 2 {
		t.Fatalf("%d built files, want the root's and apps/web's", files)
	}
}
