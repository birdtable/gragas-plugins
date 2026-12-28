// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm and the npm registry, so go-tests does
// not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's own
// temp folder. The built files are those of the committed build cases, which TestCases holds to what build writes.

package npmcheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// run runs a program in dir with a home of its own, and gives the exit code, stdout and both streams. A program that
// could not start fails the test, never skips it.
func run(t *testing.T, dir, home, program string, args ...string) (int, string, string) {
	t.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "npm_config_cache=" + filepath.Join(home, "cache")}
	var stdout, all strings.Builder
	cmd.Stdout = &both{&stdout, &all}
	cmd.Stderr = &both{&all}
	err := cmd.Run()
	if err == nil {
		return 0, stdout.String(), all.String()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), stdout.String(), all.String()
	}
	t.Fatalf("%s %s could not run: %v: the test needs node with npm on the PATH", program, strings.Join(args, " "), err)
	return 0, "", ""
}

// both writes to each of its builders.
type both []*strings.Builder

func (b *both) Write(p []byte) (int, error) {
	for _, one := range *b {
		one.Write(p)
	}
	return len(p), nil
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string, into any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

type build struct {
	OK struct {
		Files []struct{ Path, Text, Role string }
		Lines []struct{ Folder, File, At, Target string }
	}
}

// project is a made-up project with the files of the build case placed, and in each folder of a line the project's own
// config: with the line, or without it. Its own config has one rule that no example below breaks, since Stylelint does
// not run with none.
func project(t *testing.T, caseName string, line bool) string {
	t.Helper()
	var b build
	read(t, filepath.Join("..", "4.0.1", "testdata", "cases", caseName, "response.json"), &b)
	dir := t.TempDir()
	for _, f := range b.OK.Files {
		write(t, filepath.Join(dir, ".gragas", "presets", "stylelint", f.Path), f.Text)
	}
	if len(b.OK.Lines) == 0 {
		t.Fatalf("%s adds no line", caseName)
	}
	for _, l := range b.OK.Lines {
		if l.At != "/extends" {
			t.Fatalf("the line stands at %s", l.At)
		}
		config := map[string]any{"rules": map[string]any{"no-empty-source": true}}
		if line {
			config["extends"] = []string{l.Target}
		}
		text, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(dir, l.File), string(text))
	}
	return dir
}

// stylelint installs the locked Stylelint in a temp folder and gives its program and the home of the runs.
func stylelint(t *testing.T) (string, string) {
	t.Helper()
	tool, home := t.TempDir(), t.TempDir()
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "stylelint", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, _, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	return filepath.Join(tool, "node_modules", "stylelint", "bin", "stylelint.mjs"), home
}

// TestAProjectReadsThePlacedFile: a made-up project whose own config extends the placed file is red on a bad example
// under the locked Stylelint. Risk: a built file the project's config does not read, or whose overrides Stylelint
// takes in another order or against another folder than build means. Planted failure: the same project without the
// line passes the bad examples, so it is the line that brings the rules.
func TestAProjectReadsThePlacedFile(t *testing.T) {
	bin, home := stylelint(t)
	const (
		hex  = "a { color: #fff; }\n"
		deep = "a { b { c { d { color: red; } } } }\n"
		px   = "a { width: 1px; }\n"
	)
	for _, c := range []struct {
		name, built, file, source string
		line                      bool
		// rule is the one the run is red for, "" where it is green.
		rule string
	}{
		{"a bad example", "31-build", "a.css", hex, true, "color-no-hex"},
		{"a good example", "31-build", "a.css", "a { color: blue; }\n", true, ""},
		{"a bad example without the line", "31-build", "a.css", hex, false, ""},
		{"the root", "9-build", "a.css", hex, true, "color-no-hex"},
		{"a folder at report", "9-build", "legacy/a.css", hex, true, ""},
		{"a package", "9-build", "apps/web/a.css", deep, true, "max-nesting-depth"},
		{"a package without the line", "9-build", "apps/web/a.css", deep, false, ""},
		{"a folder with another value", "9-build", "apps/web/legacy/a.css", deep, true, ""},
		{"files of a rule", "9-build", "apps/web/theme/a.css", px, true, "unit-allowed-list"},
		{"a file outside them", "9-build", "apps/web/a.css", px, true, ""},
		{"a folder that leaves the rule out", "9-build", "apps/web/theme/old/a.css", px, true, ""},
	} {
		dir := project(t, c.built, c.line)
		write(t, filepath.Join(dir, c.file), c.source)
		code, _, out := run(t, dir, home, "node", bin, c.file)
		switch {
		case c.rule == "" && code != 0:
			t.Errorf("%s: stylelint exited %d, want green:\n%s", c.name, code, out)
		case c.rule != "" && (code != 2 || !strings.Contains(out, c.rule)):
			t.Errorf("%s: stylelint exited %d, want red for %s:\n%s", c.name, code, c.rule, out)
		}
	}

	// The print of the built file that the entries case holds is the real one.
	var entries struct {
		Body struct {
			Have []struct{ Stdout struct{ Text string } }
		}
	}
	read(t, filepath.Join("..", "4.0.1", "testdata", "cases", "11-entries", "request.json"), &entries)
	dir := project(t, "31-build", true)
	write(t, filepath.Join(dir, "probe.css"), "")
	code, stdout, out := run(t, dir, home, "node", bin, "--print-config", "probe.css", "--config", ".gragas/presets/stylelint/stylelint.config.mjs")
	if code != 0 || len(entries.Body.Have) != 1 {
		t.Fatalf("--print-config exited %d:\n%s", code, out)
	}
	if stdout != entries.Body.Have[0].Stdout.Text {
		t.Errorf("the print is\n%s\nand case 11-entries holds\n%s", stdout, entries.Body.Have[0].Stdout.Text)
	}
}

// recorded is the tool version of the recorded entries run (testdata/recordings).
const recorded = "18.2.0"

// same reports whether two JSON values are one value; none is only none.
func same(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	for _, one := range []struct {
		text []byte
		into *any
	}{{a, &x}, {b, &y}} {
		if len(one.text) == 0 {
			continue
		}
		if err := json.Unmarshal(one.text, one.into); err != nil {
			t.Fatal(err)
		}
	}
	return reflect.DeepEqual(x, y)
}

// readBack is the entries the plugin's program reads of a built file, over the real Stylelint's print of it for a
// stylesheet in the package's folder.
func readBack(t *testing.T, program, bin, home, folder, text string) []wire.Entry {
	t.Helper()
	dir := t.TempDir()
	built := filepath.Join(dir, ".gragas", "presets", "stylelint", folder, "stylelint.config.mjs")
	write(t, built, text)
	probe := filepath.Join(dir, folder, "probe.css")
	write(t, probe, "")
	code, stdout, out := run(t, dir, home, "node", bin, "--print-config", probe, "--config", built)
	if code != 0 {
		t.Fatalf("--print-config exited %d:\n%s", code, out)
	}
	exit, cut := 0, false
	body, err := json.Marshal(wire.EntriesRequest{Target: "source", Gathered: wire.Gathered{
		ToolVersion: recorded, Scratch: dir,
		Config: []wire.Config{{Path: path.Join(folder, "stylelint.config.mjs"), Data: &wire.Bytes{Data: []byte(text)}}},
		Have:   []wire.Result{{Kind: wire.KindRun, Exit: &exit, Cut: &cut, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{Data: []byte{}}, Files: []wire.File{}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(wire.Request{Contract: 4, Features: []string{}, Op: "entries", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program)
	cmd.Stdin = bytes.NewReader(request)
	answer, err := cmd.Output()
	if err != nil {
		t.Fatalf("entries: %v", err)
	}
	var resp struct {
		OK    *wire.EntriesResponse
		Error json.RawMessage
	}
	if err := json.Unmarshal(answer, &resp); err != nil || resp.OK == nil {
		t.Fatalf("entries answered %s (%v)", answer, err)
	}
	return resp.OK.Entries
}

// TestPlainBuildsReadBack: of every build case with no own config and no decision, each package's built file, loaded
// by the locked Stylelint and read by entries, gives every asked entry that is not on trial, with its value, options
// and severity, and no key besides those on trial and the manifest's build.readback.defaults. What build lists as
// not done excuses nothing. A case that build refuses has no file to read.
func TestPlainBuildsReadBack(t *testing.T) {
	bin, home := stylelint(t)
	program := filepath.Join(t.TempDir(), "plugin.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	var manifest struct {
		Build struct{ Readback struct{ Defaults []string } }
	}
	read(t, filepath.Join("..", "4.0.1", "plugin.json"), &manifest)

	cases, err := filepath.Glob(filepath.Join("..", "4.0.1", "testdata", "cases", "*-build"))
	if err != nil {
		t.Fatal(err)
	}
	packages := 0
	for _, dir := range cases {
		var request struct{ Body wire.BuildRequest }
		var response struct {
			OK    *wire.BuildResponse
			Error json.RawMessage
		}
		read(t, filepath.Join(dir, "request.json"), &request)
		read(t, filepath.Join(dir, "response.json"), &response)
		req, name := request.Body, filepath.Base(dir)
		if req.ToolVersion != recorded {
			t.Errorf("%s builds for %s, and the recorded entries run is of %s", name, req.ToolVersion, recorded)
		}
		if len(req.Own)+len(req.LeftOut)+len(req.Level)+len(req.Changed)+len(req.Shown) > 0 {
			continue
		}
		if response.OK == nil {
			t.Logf("%s is refused, so it has no file to read", name)
			continue
		}
		for _, pkg := range req.Packages {
			i := slices.IndexFunc(response.OK.Files, func(f wire.BuiltFile) bool { return f.Role == wire.RoleBuilt && f.Folder == pkg.Folder })
			if i < 0 {
				t.Errorf("%s: no built file for the package %q", name, pkg.Folder)
				continue
			}
			packages++
			got := map[string]wire.Entry{}
			for _, e := range readBack(t, program, bin, home, pkg.Folder, response.OK.Files[i].Text) {
				if _, twice := got[e.Key]; twice {
					t.Errorf("%s: %s is read twice", name, e.Key)
				}
				got[e.Key] = e
			}
			asked := map[string]bool{}
			for _, want := range pkg.Entries {
				asked[want.Key] = true
				if want.Trial {
					continue
				}
				e, ok := got[want.Key]
				// an entry of some files is off elsewhere, and reads as asked in the exception of its files
				if ok && len(want.Files) > 0 {
					i := slices.IndexFunc(e.Except, func(x wire.Except) bool { return slices.Equal(x.Files, want.Files) })
					if e.On || i < 0 {
						t.Errorf("%s: %s of %q is read as %+v", name, want.Key, want.Files, e)
						continue
					}
					x := e.Except[i]
					e = wire.Entry{Key: e.Key, On: *x.On, Severity: x.Severity, Value: x.Value, Options: x.Options}
				}
				// an entry on with no value is written true
				valued := same(t, e.Value, want.Value) || len(want.Value) == 0 && string(e.Value) == "true"
				switch {
				case !ok:
					t.Errorf("%s: %s is not read back", name, want.Key)
				case e.On == want.Off:
					t.Errorf("%s: %s is read on=%v, and was asked off=%v", name, want.Key, e.On, want.Off)
				case !want.Off && (!valued || !same(t, e.Options, want.Options) || e.Severity != want.Severity):
					t.Errorf("%s: %s is read as value %s, options %s, severity %q, and was asked as value %s, options %s, severity %q",
						name, want.Key, e.Value, e.Options, e.Severity, want.Value, want.Options, want.Severity)
				}
			}
			for key := range got {
				if !asked[key] && !slices.Contains(manifest.Build.Readback.Defaults, key) {
					t.Errorf("%s: %s is read, and no entry asks it", name, key)
				}
			}
		}
	}
	if packages == 0 {
		t.Fatal("no plain build case was read back")
	}
	t.Logf("%d package(s) read back", packages)
}
