package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// write makes one file and the folders above it.
func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// folder is a folder of the test's own.
func folder(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

// nodeIn runs node in dir, or where the test stands for "", and gives what it printed.
func nodeIn(node, dir string, args ...string) (string, error) {
	cmd := exec.Command(node, args...)
	cmd.Dir = dir
	got, err := cmd.CombinedOutput()
	return string(got), err
}

// reporterPackage is a stand-in for @cspell/cspell-json-reporter whose reporter says where it came from.
func reporterPackage(t *testing.T, root, says string) {
	t.Helper()
	dir := filepath.Join(root, "node_modules", "@cspell", "cspell-json-reporter")
	write(t, filepath.Join(dir, "package.json"), `{"type": "module", "exports": {".": {"import": "./index.js"}}}`)
	write(t, filepath.Join(dir, "index.js"), "export const getReporter = () => \""+says+"\";\n")
}

// TestTheReporterIsTheTools: cspell looks a package name up from the working folder first, so the run names a file the
// plan places, which takes the JSON reporter from the running cspell's own install. Planted: a package of the same name
// in the working folder, where the placed file lies too.
func TestTheReporterIsTheTools(t *testing.T) {
	res := answer(t, read(t, bundle, "testdata", "cases", "3-plan", "request.json"))
	var out wire.Response
	var plan wire.PlanResponse
	if err := json.Unmarshal(res, &out); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(out.OK, &plan); err != nil {
		t.Fatalf("%v: %s", err, res)
	}
	run := plan.Steps[0].Run
	at := slices.Index(run.Argv, "--reporter")
	if at < 0 || at+1 >= len(run.Argv) {
		t.Fatalf("the run names no reporter: %q", run.Argv)
	}
	name, placed := strings.CutPrefix(run.Argv[at+1], "{scratch}/")
	i := slices.IndexFunc(run.Place, func(f wire.File) bool { return f.Path == name })
	if !placed || i < 0 {
		t.Fatalf("the reporter %q is no file the plan places", run.Argv[at+1])
	}

	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	root := folder(t)
	tool, checked := filepath.Join(root, "tool"), filepath.Join(root, "checked")
	reporterPackage(t, tool, "the tool's")
	reporterPackage(t, checked, "planted")
	bin := filepath.Join(tool, "node_modules", "cspell", "bin.mjs")
	// The stand-in for cspell: it imports the reporter it is given and prints what that reporter is.
	write(t, bin, "import { pathToFileURL } from 'node:url';\n"+
		"const { getReporter } = await import(pathToFileURL(process.argv[2]).href);\n"+
		"process.stdout.write(getReporter());\n")
	write(t, filepath.Join(checked, name), string(run.Place[i].Data.Data))

	got, err := nodeIn(node, checked, bin, filepath.Join(checked, name))
	if err != nil || got != "the tool's" {
		t.Errorf("the reporter is %q (%v), want the tool's", got, err)
	}
}
