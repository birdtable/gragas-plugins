// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm, git and the npm registry, so go-tests
// does not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's
// own temp folder. The built script is that of the committed build case, which TestCases holds to what build writes:
// the entries targets at error and FILE_DOES_NOT_EXIST off, and the folder examples left out.

package npmcheck

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-testkit"
)

const packed = ".gragas/pack/made-up-pkg-1.0.0.tgz"

type world struct {
	t                  *testing.T
	dir, home, modules string
}

// run runs a program in dir with a home of its own, and gives the exit code and both streams. A program that could
// not start fails the test, never skips it.
func (w *world) run(dir, program string, args ...string) (int, string) {
	w.t.Helper()
	path, err := exec.LookPath(program)
	if err != nil {
		w.t.Fatalf("%s could not run: %v: the test needs node with npm, and git", program, err)
	}
	env := testkit.ChildEnv(w.t)
	env.Set(testkit.Home, w.home)
	own := env.Environ("PATH="+os.Getenv("PATH"), "npm_config_cache="+filepath.Join(w.home, "cache"))
	r := testkit.Program(path).Dir(dir).Env(own...).Run(args...)
	if r.Code < 0 {
		w.t.Fatalf("%s could not run: %s: the test needs node with npm, and git", program, r.Stderr)
	}
	return r.Code, r.Out()
}

func (w *world) ok(program string, args ...string) {
	w.t.Helper()
	if code, out := w.run(w.dir, program, args...); code != 0 {
		w.t.Fatalf("%s %v exited %d:\n%s", program, args, code, out)
	}
}

func (w *world) write(name string, data []byte) {
	w.t.Helper()
	file := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) read(name string) []byte {
	w.t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		w.t.Fatal(err)
	}
	return b
}

func (w *world) remove(name string) {
	w.t.Helper()
	root, err := os.OpenRoot(w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := confine.RemoveAll(root, name); err != nil {
		w.t.Fatal(err)
	}
}

// locked installs the locked publint in a temp folder.
func locked(t *testing.T) (string, string) {
	t.Helper()
	w := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		w.write(name, w.read(filepath.Join("..", "..", "..", "tools", "publint", name)))
	}
	w.ok("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund")
	return filepath.Join(w.dir, "node_modules"), w.home
}

// manifest is a package.json that is good as it stands, with members set over it; a nil one is taken out.
func manifest(over map[string]any) map[string]any {
	m := map[string]any{
		"name": "made-up-pkg", "version": "1.0.0", "type": "module", "license": "MIT", "files": []string{"dist"},
		"exports": map[string]any{".": "./dist/index.js"},
		// Each would leave a mark if anything ran it.
		"scripts": map[string]string{"prepare": "touch ran", "prepack": "touch ran", "postpack": "touch ran"},
	}
	maps.Copy(m, over)
	maps.DeleteFunc(m, func(_ string, v any) bool { return v == nil })
	return m
}

func (w *world) manifest(name string, m map[string]any) {
	w.t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		w.t.Fatal(err)
	}
	w.write(name, b)
}

// project is a made-up repository with the built script, publint installed and one package with one file.
func project(t *testing.T, modules, home string, over map[string]any) *world {
	t.Helper()
	w := &world{t: t, dir: testkit.TempDir(t), home: home, modules: modules}
	var built struct {
		OK struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(w.read(filepath.Join("..", "1.0.0", "testdata", "cases", "2-build", "response.json")), &built); err != nil {
		t.Fatal(err)
	}
	for _, f := range built.OK.Files {
		w.write(filepath.Join(".gragas", "presets", "publint", f.Path), []byte(f.Text))
	}
	testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
	w.write(".gitignore", []byte(".gragas/pack/\nnode_modules\n"))
	w.manifest("package.json", manifest(over))
	w.write("dist/index.js", []byte("export const a = 1\n"))
	w.ok("git", "init", "-q")
	w.ok("git", "add", ".gitignore", "package.json")
	return w
}

func (w *world) pack() {
	w.t.Helper()
	w.remove(".gragas/pack")
	w.write(".gragas/pack/.keep", nil)
	w.ok("npm", "pack", "--ignore-scripts", "--pack-destination", ".gragas/pack")
}

func (w *world) check(name string, green bool, wants ...string) {
	w.t.Helper()
	code, out := w.run(w.dir, "node", ".gragas/presets/publint/run.mjs")
	if (code == 0) != green {
		w.t.Errorf("%s: exit %d:\n%s", name, code, out)
	}
	for _, want := range wants {
		if !strings.Contains(out, want) {
			w.t.Errorf("%s: no %q in:\n%s", name, want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(w.dir, "ran")); err == nil {
		w.t.Errorf("%s: a script of the project ran", name)
	}
}

// rules writes members in front of those the built script holds.
func (w *world) rules(members string) {
	w.t.Helper()
	name := ".gragas/presets/publint/run.mjs"
	script := string(w.read(filepath.Join(w.dir, name)))
	from := strings.Index(script, "const RULES = {")
	if from < 0 {
		w.t.Fatal("the script has no rules")
	}
	// A run with members of its own before: they are taken out first.
	head, rest := script[:from+len("const RULES = {")], script[from+len("const RULES = {"):]
	if at := strings.Index(rest, `"FILE_DOES_NOT_EXIST"`); at > 0 {
		rest = rest[at:]
	}
	w.write(name, []byte(head+members+rest))
}

// TestTheBuiltScriptJudgesAPack: the good example and the bad ones, each on a pack made here and the locked publint.
func TestTheBuiltScriptJudgesAPack(t *testing.T) {
	modules, home := locked(t)
	good := project(t, modules, home, nil)
	good.check("no pack", false, "there is no pack")
	good.pack()
	good.check("good", true, `the package in "." is judged`)

	// A name longer than a tar header's first field.
	long := "dist/" + strings.Repeat("d", 90) + "/" + strings.Repeat("f", 60) + ".js"
	w := project(t, modules, home, map[string]any{"exports": map[string]any{".": "./" + long}})
	w.write(long, []byte("export const b = 1\n"))
	w.pack()
	w.check("a long name", true)

	for member, value := range map[string]any{
		"exports": map[string]any{".": "./dist/gone.js"},
		"imports": map[string]any{"#a": "./dist/gone.js"},
		"main":    "dist/gone.js",
		"module":  "./dist/gone.js",
		"types":   "./dist/gone.d.ts",
		"browser": "./dist/gone.js",
		"bin":     map[string]any{"made-up": "./dist/gone.js"},
	} {
		// FILE_DOES_NOT_EXIST is off in this script: the script's own check stays.
		w := project(t, modules, home, map[string]any{member: value})
		w.pack()
		w.check(member, false, "error targets in", member+" names")
	}
	w = project(t, modules, home, map[string]any{"browser": map[string]any{"./dist/index.js": "./dist/gone.js"}})
	w.pack()
	w.check("a browser map", false, `browser names \"./dist/gone.js\"`)
	w = project(t, modules, home, map[string]any{"browser": map[string]any{"./dist/index.js": false, "fs": "left-pad"}})
	w.pack()
	w.check("a browser map of no file", true)
	w = project(t, modules, home, map[string]any{"imports": map[string]any{"#a/*": "./dist/none/*.js", "#b": "left-pad"}})
	w.pack()
	w.check("a pattern that matches nothing", false, `imports names \"./dist/none/*.js\"`)
	w = project(t, modules, home, map[string]any{"exports": map[string]any{".": map[string]any{"made-up": "./src/a.ts", "default": "./dist/index.js"}}})
	w.pack()
	w.check("every branch", false, "src/a.ts")

	// npm does not write publishConfig over the members, so what a user gets is the member.
	w = project(t, modules, home, map[string]any{"exports": nil, "main": "dist/gone.js", "publishConfig": map[string]any{"main": "dist/index.js"}})
	w.pack()
	w.check("publishConfig", false, "publishConfig has another main", `main names \"dist/gone.js\"`)

	// publint is given the pack's files: only their text says this one is CommonJS.
	w = project(t, modules, home, nil)
	w.write("dist/index.js", []byte("module.exports = 1\n"))
	w.pack()
	w.check("the pack's own files", true, "FILE_INVALID_FORMAT")

	// A value out of the project never starts a line of the log.
	w = project(t, modules, home, map[string]any{"main": "./a\n::error::made-up"})
	w.pack()
	w.check("a line break in a target", false, `a\\n::error::made-up`)
	if _, out := w.run(w.dir, "node", ".gragas/presets/publint/run.mjs"); strings.Contains(out, "\n::") {
		t.Errorf("a value starts a line:\n%s", out)
	}

	// A code no entry names counts at publint's own level.
	w = project(t, modules, home, map[string]any{"type": nil, "license": nil})
	w.pack()
	w.check("a code no entry names", true, "USE_TYPE")
	// What an entry says of that code holds: error is red, off is not printed.
	w.rules(`"USE_TYPE":"error",`)
	w.check("a code set to error", false, "error USE_TYPE in")
	w.rules(`"USE_TYPE":"off",`)
	w.check("a code set to off", true)
	if _, out := w.run(w.dir, "node", ".gragas/presets/publint/run.mjs"); strings.Contains(out, "USE_TYPE") {
		t.Errorf("a code that is off is printed:\n%s", out)
	}
}

// archive is a tar of the members, gzipped.
func archive(t *testing.T, members []*tar.Header, data string) []byte {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for _, h := range members {
		h.Mode = int64(fs.FileMode(0o644))
		body := ""
		if h.Typeflag == tar.TypeReg {
			body = data
		}
		h.Size = int64(len(body))
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(tw, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return zipped(t, raw.Bytes())
}

func zipped(t *testing.T, b []byte) []byte {
	t.Helper()
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	if _, err := z.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func plain(t *testing.T, b []byte) []byte {
	t.Helper()
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestAPackThatIsNotAccountedForIsRed: what a reader would stop at, or an unpacker would take otherwise.
func TestAPackThatIsNotAccountedForIsRed(t *testing.T) {
	modules, home := locked(t)
	w := project(t, modules, home, nil)
	reg := func(name string) *tar.Header { return &tar.Header{Name: name, Typeflag: tar.TypeReg} }
	one := archive(t, []*tar.Header{reg("package/a.js")}, "x")
	whole := plain(t, one)
	wrong := slices.Clone(whole)
	wrong[0] = 'q'
	for name, c := range map[string]struct {
		pack []byte
		why  string
	}{
		"not gzip":         {[]byte("no"), "does not unpack"},
		"a wrong checksum": {zipped(t, wrong), "checksum is wrong"},
		"cut in a member":  {zipped(t, whole[:512]), "cut short"},
		"no end marker":    {zipped(t, whole[:1024]), "no end marker"},
		"a strange entry":  {archive(t, []*tar.Header{{Name: "package/p", Typeflag: tar.TypeFifo}}, ""), "an entry of the type"},
		"a name twice":     {archive(t, []*tar.Header{reg("package/a.js"), reg("package/a.js")}, "x"), "twice"},
		"two folders":      {archive(t, []*tar.Header{reg("package/a.js"), reg("other/a.js")}, "x"), "more than one first folder"},
		"a climbing name":  {archive(t, []*tar.Header{reg("package/../a.js")}, "x"), "a member named"},
		"no package.json":  {one, "no package.json"},
	} {
		w.write(packed, c.pack)
		w.check(name, false, c.why)
	}
}

// TestTheRunIsRedWhereItCannotJudge: the pack's place, its age, the packages and publint's own version.
func TestTheRunIsRedWhereItCannotJudge(t *testing.T) {
	modules, home := locked(t)

	w := project(t, modules, home, nil)
	w.pack()
	w.write(".gragas/pack/second.tgz", w.read(filepath.Join(w.dir, packed)))
	w.check("two packs", false, "more than one pack")
	w.remove(".gragas/pack/second.tgz")
	w.write(".gragas/pack/gone/stray.tgz", w.read(filepath.Join(w.dir, packed)))
	w.check("a pack of no package", false, "belongs to no package")
	w.remove(".gragas/pack/gone")

	w.manifest("package.json", manifest(map[string]any{"version": "1.0.1"}))
	w.check("an older version", false, "version differs")
	w.manifest("package.json", manifest(map[string]any{"type": nil}))
	w.check("another type", false, "type differs")
	w.manifest("package.json", manifest(nil))

	w.ok("git", "add", "-f", packed)
	w.check("a tracked pack", false, "git tracks .gragas/pack")
	w.ok("git", "rm", "-q", "--cached", packed)
	// A submodule at the folder's own name: git lists the folder, and no file below it.
	for _, name := range []string{".gragas/pack", ".gragas"} {
		w.ok("git", "update-index", "--add", "--cacheinfo", "160000,"+strings.Repeat("1", 40)+","+name)
		w.check("a submodule at "+name, false, "git tracks")
		w.ok("git", "update-index", "--force-remove", name)
	}

	root, err := os.OpenRoot(w.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	if err := confine.RenameNoReplace(root, packed, "kept.tgz"); err != nil {
		t.Fatal(err)
	}
	testkit.Link(t, filepath.Join(w.dir, "kept.tgz"), filepath.Join(w.dir, packed))
	w.check("a link", false, "a link, or no file")
	w.pack()

	// A fixture with a name and a version is a package: only a folder left out by a decision is passed over, and said.
	w.manifest("fixtures/a/package.json", manifest(map[string]any{"name": "a-fixture"}))
	w.manifest("examples/b/package.json", manifest(map[string]any{"name": "an-example"}))
	w.manifest("private/package.json", map[string]any{"name": "p", "version": "1.0.0", "private": true})
	w.ok("git", "add", "fixtures", "examples", "private")
	w.check("a fixture", false, `error in "fixtures/a": there is no pack`, `the package in "examples/b" is left out by a decision`, `"private" is not judged`)

	w.write("fixtures/a/package.json", []byte("{"))
	w.check("a package.json that does not parse", false, "its package.json does not parse")
	w.remove("fixtures/a/package.json")
	w.check("a package.json that is gone", false, "its package.json is tracked and gone")

	other := filepath.Join(testkit.TempDir(t), "node_modules")
	if err := os.CopyFS(other, os.DirFS(modules)); err != nil {
		t.Fatal(err)
	}
	w.remove("node_modules")
	testkit.Link(t, other, filepath.Join(w.dir, "node_modules"))
	version := filepath.Join(other, "publint", "package.json")
	if err := os.WriteFile(version, bytes.Replace(w.read(version), []byte(`"0.3.25"`), []byte(`"0.3.26"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	w.check("another publint", false, "this run takes publint 0.3.25")
}
