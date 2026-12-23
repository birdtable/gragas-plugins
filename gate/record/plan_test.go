package main

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const goodCalls = `{"tool":"a-tool","version":"1.2.3","calls":[{"op":"entries","config":["a.toml"]},{"op":"findings","fixtures":["src/x"]}]}`

// TestMain lets a copy of this test binary stand in as npm, on every system: it passes where the
// package.json in its folder is the pinned install's.
func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), programEnding(os.Args[0])) == "npm" {
		b, err := os.ReadFile("package.json")
		if err != nil || !strings.Contains(string(b), "the-pinned-install") {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// programEnding is what this system ends a program's name with, read off a program's own name. A test
// binary's ".test" is no part of it.
func programEnding(program string) string {
	return strings.TrimPrefix(filepath.Ext(program), ".test")
}

// tree writes the files of a sound tree, then change's over them.
func tree(t *testing.T, change map[string]string) string {
	t.Helper()
	files := map[string]string{
		"RELEASES":                               "# released\nother/v3.0.0 abc\n",
		"tools.yaml":                             "tools:\n  - id: rowed\n    version: 1.0.0\n",
		"tools/a-tool.mod":                       "module tools\n\ntool example.test/m/v2/cmd/a-tool\n\nrequire (\n\texample.test/m/v2 v1.2.3 // indirect\n)\n",
		"plugins/a/3.0.0/manifest.json":          `{"tool":"a-tool"}`,
		"plugins/a/3.0.0/testdata/record.json":   goodCalls,
		"plugins/a/3.0.0/testdata/record/a.toml": "x",
		"plugins/a/3.0.0/testdata/record/src/x":  "x",
	}
	maps.Copy(files, change)
	root := t.TempDir()
	for name, text := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestThePlanTakesOnlyWhatItCanCheck: the record job runs what a branch says, so a name that is no folder,
// a call that could carry a command line or leave the bundle's inputs, a tool with no pin at the version
// asked and a released bundle are each refused before anything runs.
func TestThePlanTakesOnlyWhatItCanCheck(t *testing.T) {
	t.Parallel()
	p, err := readPlan(tree(t, nil), "a")
	if err != nil {
		t.Fatal(err)
	}
	if p.Bundle != "plugins/a/3.0.0" || p.Pin.Package != "example.test/m/v2/cmd/a-tool" || len(p.Inputs) != 2 {
		t.Fatalf("the sound tree's plan is %+v", p)
	}
	const file = "plugins/a/3.0.0/testdata/record.json"
	with := func(old, neu string) map[string]string {
		return map[string]string{file: strings.Replace(goodCalls, old, neu, 1)}
	}
	for name, c := range map[string]struct {
		plugin string
		change map[string]string
		want   string
	}{
		"no such folder":      {"b", nil, "no folder under plugins/"},
		"a path as a name":    {"a/../a", nil, "no folder under plugins/"},
		"unknown key":         {"a", with(`"op":"entries",`, `"op":"entries","run":"x",`), "unknown field"},
		"unknown op":          {"a", with("findings", "plan"), "is not entries or findings"},
		"no call":             {"a", map[string]string{file: `{"tool":"a-tool","version":"1.2.3","calls":[]}`}, "names no call"},
		"absolute path":       {"a", with("a.toml", "/etc/passwd"), "no file of testdata/record/"},
		"dot dot":             {"a", with("a.toml", "../record.json"), "no file of testdata/record/"},
		"a flag as a file":    {"a", map[string]string{file: strings.Replace(goodCalls, "a.toml", "--x", 1), "plugins/a/3.0.0/testdata/record/--x": "x"}, "no file of testdata/record/"},
		"another tool":        {"a", with(`"tool":"a-tool"`, `"tool":"rowed"`), "is not the manifest's"},
		"another version":     {"a", with("1.2.3", "1.2.4"), "pins example.test/m/v2 v1.2.3"},
		"newest":              {"a", with("1.2.3", "latest"), "three numbers"},
		"no pin":              {"a", map[string]string{"tools/a-tool.mod": "module tools\n"}, "one tool line"},
		"released":            {"a", map[string]string{"RELEASES": "a/v3.0.0 abc\n"}, "is released"},
		"case out of range":   {"a", with(`"op":"entries",`, `"op":"entries","case":1000,`), "is not from 1 to 999"},
		"two bundles":         {"a", map[string]string{"plugins/a/3.1.0/testdata/record.json": goodCalls}, "one bundle at a time"},
		"an input lock":       {"a", npmTree("package-lock.json"), "where the pinned install does"},
		"a shrinkwrap":        {"a", npmTree("npm-shrinkwrap.json"), "where the pinned install does"},
		"no program":          {"a", with2(npmTree("a.json"), "plugins/a/3.0.0/manifest.json", `{"tool":"a-tool"}`), "names no program a-tool"},
		"a tool_test, no row": {"a", map[string]string{"plugins/a/tool_test.go": "package main\n"}, "has a tool_test.go"},
	} {
		if _, err := readPlan(tree(t, c.change), c.plugin); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error holding %q", name, err, c.want)
		}
	}
}

// npmTree is a change to the sound tree: its tool has an npm lock of a scoped package, its manifest names
// that package for the program, and its bundle brings the input of that name.
func npmTree(input string) map[string]string {
	return map[string]string{
		"tools/a-tool/package.json": `{"name":"the-pinned-install"}`,
		"tools/a-tool/package-lock.json": `{"lockfileVersion":3,"packages":{"node_modules/@s/a-cli":{"version":"1.2.3",` +
			`"resolved":"https://registry.npmjs.org/@s/a-cli/-/a-cli-1.2.3.tgz","integrity":"sha512-x"}}}`,
		"plugins/a/3.0.0/manifest.json":            `{"tool":"a-tool","programs":[{"id":"a-tool","manifest":"node_modules/@s/a-cli/package.json"}]}`,
		"plugins/a/3.0.0/testdata/record/" + input: `{"name":"a-fixture"}`,
	}
}

// with2 is change with one more file of it written over.
func with2(change map[string]string, name, text string) map[string]string {
	change[name] = text
	return change
}

// TestAnInputPackageJSONStandsOverTheInstalls: a bundle may bring a package.json as a fixture (knip needs
// one). npm ci reads the pinned one first, and the input is written after it.
func TestAnInputPackageJSONStandsOverTheInstalls(t *testing.T) {
	root := tree(t, npmTree("package.json"))
	p, err := readPlan(root, "a")
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fake := t.TempDir()
	npm := filepath.Join(fake, "npm"+programEnding(self))
	if _, err := copyFile(self, npm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(npm, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", fake+string(os.PathListSeparator)+os.Getenv("PATH"))
	if found, err := exec.LookPath("npm"); err != nil || filepath.Dir(found) != fake {
		t.Fatalf("got %q %v, want the fake npm", found, err)
	}
	work := t.TempDir()
	if err := lay(root, work, filepath.Join(root, filepath.FromSlash(p.Bundle)), p, "a-tool"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(work, "package.json"))
	if err != nil || string(got) != `{"name":"a-fixture"}` {
		t.Fatalf("got %q %v, want the input", got, err)
	}
}

// TestALinkIsRefused: a symlink in the bundle could name a file outside it.
func TestALinkIsRefused(t *testing.T) {
	t.Parallel()
	root := tree(t, nil)
	if err := os.Symlink("a.toml", filepath.Join(root, "plugins", "a", "3.0.0", "testdata", "record", "link")); err != nil {
		t.Skipf("this system makes no symlink here: %v", err)
	}
	if _, err := readPlan(root, "a"); err == nil || !strings.Contains(err.Error(), "is a symlink") {
		t.Fatalf("got %v, want a refusal of the link", err)
	}
}

// TestARowOfToolsYAMLIsAPin: a tool with a row is fetched by its sha256, at the row's version alone.
func TestARowOfToolsYAMLIsAPin(t *testing.T) {
	t.Parallel()
	root := tree(t, nil)
	if p, err := readPin(root, "rowed", "1.0.0", ""); err != nil || !p.Row {
		t.Fatalf("got %+v %v, want the row", p, err)
	}
	if _, err := readPin(root, "rowed", "1.0.1", ""); err == nil {
		t.Fatal("a version off the row is taken")
	}
	if _, err := readPin(root, "absent", "1.0.0", ""); err == nil || !strings.Contains(err.Error(), "no pin of absent") {
		t.Fatalf("got %v, want no pin", err)
	}
}

// TestAToolIsBuiltFromItsModFile: the build runs where only tools/<tool>.mod says what to build. The
// module here is a folder, so nothing is fetched.
func TestAToolIsBuiltFromItsModFile(t *testing.T) {
	t.Parallel()
	src := filepath.ToSlash(tree(t, map[string]string{
		"src/go.mod":             "module example.test/m\n\ngo 1.27\n",
		"src/cmd/a-tool/main.go": "package main\n\nfunc main() {}\n",
	})) + "/src"
	root := tree(t, map[string]string{
		"tools/a-tool.mod": "module tools\n\ngo 1.27\n\ntool example.test/m/cmd/a-tool\n\nrequire example.test/m v1.2.3\n\n" +
			"replace example.test/m v1.2.3 => " + src + "\n",
	})
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	program, err := install(root, bin, plan{Calls: calls{Tool: "a-tool"}, Pin: pin{Package: "example.test/m/cmd/a-tool"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(program); err != nil {
		t.Fatal(err)
	}
}

// TestAMajorVersionIsNoPartOfAToolsName: a module past v1 ends its path in /vN, and the tool is named by the
// part before it.
func TestAMajorVersionIsNoPartOfAToolsName(t *testing.T) {
	t.Parallel()
	mod := func(pkg string) string {
		return "module tools\n\ntool " + pkg + "\n\nrequire " + pkg + " v8.1.0\n"
	}
	if p, err := modPin(mod("example.test/a-tool/v8"), "a-tool", "8.1.0"); err != nil || p.Package != "example.test/a-tool/v8" {
		t.Fatalf("got %+v %v, want the pin", p, err)
	}
	for _, pkg := range []string{"example.test/other/v8", "example.test/a-tool/v1", "example.test/a-tool/vendored"} {
		if _, err := modPin(mod(pkg), "a-tool", "8.1.0"); err == nil || !strings.Contains(err.Error(), "one tool line") {
			t.Errorf("%s: got %v, want it refused", pkg, err)
		}
	}
}

// TestAnNpmLockIsAPin: npm ci checks what the lock says, so a lock that points elsewhere, gives no digest
// or holds another version is refused.
func TestAnNpmLockIsAPin(t *testing.T) {
	t.Parallel()
	const good = `{"lockfileVersion":3,"packages":{"":{},"node_modules/e":{"version":"1.0.0","resolved":"https://registry.npmjs.org/e/-/e-1.0.0.tgz","integrity":"sha512-x"}}}`
	if p, err := npmPin([]byte(good), "node_modules/e", "e", "1.0.0"); err != nil || !p.Npm {
		t.Fatalf("got %+v %v, want the lock", p, err)
	}
	for name, c := range map[string]struct{ old, neu string }{
		"another registry": {"registry.npmjs.org", "example.test"},
		"no integrity":     {"sha512-x", ""},
		"a link":           {`"version":"1.0.0",`, `"version":"1.0.0","link":true,`},
		"another version":  {`"1.0.0",`, `"1.0.1",`},
		"an old lock":      {`"lockfileVersion":3`, `"lockfileVersion":1`},
	} {
		if _, err := npmPin([]byte(strings.Replace(good, c.old, c.neu, 1)), "node_modules/e", "e", "1.0.0"); err == nil {
			t.Errorf("%s: taken", name)
		}
	}
}

// TestNodeIsCopiedToTheRunsOwnFolder: a script tool runs as node, and the node gragas is given must lie in a
// folder of the run's own.
func TestNodeIsCopiedToTheRunsOwnFolder(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	node := "node" + programEnding(self)
	src := tree(t, map[string]string{"bin/" + node: "a program"})
	if err := os.Chmod(filepath.Join(src, "bin", node), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(src, "bin"))
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	dir, err := ownNode(bin)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(filepath.Join(dir, node))
	if err != nil || !info.Mode().IsRegular() || filepath.Dir(dir) != bin {
		t.Fatalf("got %v %v in %s, want a file of the run's own", info, err, dir)
	}
	// LookPath of a path asks whether this system would start it.
	if _, err := exec.LookPath(filepath.Join(dir, "node")); err != nil {
		t.Fatal(err)
	}
}

// TestAReleasedBundleIsPassedOver: a released bundle keeps its record.json, so a plugin's next version is
// the one recorded; with released ones alone the plugin is refused as released.
func TestAReleasedBundleIsPassedOver(t *testing.T) {
	t.Parallel()
	next := map[string]string{
		"RELEASES":                               "a/v3.0.0 abc\n",
		"plugins/a/3.1.0/manifest.json":          `{"tool":"a-tool"}`,
		"plugins/a/3.1.0/testdata/record.json":   goodCalls,
		"plugins/a/3.1.0/testdata/record/a.toml": "x",
		"plugins/a/3.1.0/testdata/record/src/x":  "x",
	}
	if p, err := readPlan(tree(t, next), "a"); err != nil || p.Bundle != "plugins/a/3.1.0" {
		t.Fatalf("got %+v %v, want the unreleased 3.1.0", p, err)
	}
	next["RELEASES"] = "a/v3.0.0 abc\na/v3.1.0 def\n"
	if _, err := readPlan(tree(t, next), "a"); err == nil || !strings.Contains(err.Error(), "is released") {
		t.Fatalf("got %v, want a refusal of released bundles", err)
	}
}
