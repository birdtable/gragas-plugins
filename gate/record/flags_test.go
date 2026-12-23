package main

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	flagPkg = "example.test/a-tool/v8"
	tagged  = "-tags=gore2regex"
	stamped = "-ldflags=-X=example.test/a-tool/v8/version.Version=8.1.0"
)

func installLine(words ...string) []byte {
	return []byte(`{"wiring":{"install":["` + strings.Join(words, `","`) + `"]}}`)
}

// TestTheBuildTakesTheInstallLinesFlags: the answers recorded are the ones of the program a user installs,
// and a branch puts no text of its own into the build.
func TestTheBuildTakesTheInstallLinesFlags(t *testing.T) {
	t.Parallel()
	const at = flagPkg + "@v8.1.0"
	for name, c := range map[string]struct {
		manifest []byte
		want     []string
	}{
		"no install line": {[]byte(`{}`), nil},
		"no flag":         {installLine("go", "install", at), nil},
		"both flags":      {installLine("go", "install", tagged, stamped, at), []string{tagged, stamped}},
	} {
		if got, err := buildFlags(c.manifest, flagPkg, "8.1.0"); err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q %v, want %q", name, got, err, c.want)
		}
	}
	for name, manifest := range map[string][]byte{
		"another tag":            installLine("go", "install", "-tags=other", at),
		"one tag more":           installLine("go", "install", tagged+",other", at),
		"another linker flag":    installLine("go", "install", "-ldflags=-extld=x", at),
		"more after the version": installLine("go", "install", stamped+" -extld=x", at),
		"another version stamp":  installLine("go", "install", strings.Replace(stamped, "8.1.0", "9.0.0", 1), at),
		"another flag":           installLine("go", "install", "-toolexec=x", at),
		"a flag twice":           installLine("go", "install", tagged, tagged, at),
		"another package":        installLine("go", "install", "example.test/other@v8.1.0"),
		"another command":        installLine("go", "run", at),
		"another program":        installLine("sh", "install", at),
		"one word":               installLine("go"),
		"not json":               []byte(`{`),
	} {
		if got, err := buildFlags(manifest, flagPkg, "8.1.0"); err == nil {
			t.Errorf("%s: taken as %q", name, got)
		}
	}
}

// TestAToolIsBuiltWithItsFlags: the program's own build record names what it was built with.
func TestAToolIsBuiltWithItsFlags(t *testing.T) {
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
	program, err := install(root, bin, plan{
		Calls: calls{Tool: "a-tool"}, Pin: pin{Package: "example.test/m/cmd/a-tool"}, Flags: []string{tagged},
	})
	if err != nil {
		t.Fatal(err)
	}
	info, err := buildinfo.ReadFile(program)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range info.Settings {
		if s.Key == "-tags" && s.Value == "gore2regex" {
			return
		}
	}
	t.Fatalf("built with %v, want the tag", info.Settings)
}
