// Package wasm builds a plugin's committed module on a hosted runner, for golden-update.yml.
package wasm

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write one plugin's plugin.wasm and its digest (gate/wasm-update.sh)")

var root = filepath.Join("..", "..")

// matched is the folders a -run pattern's second part names; a pattern with no second part names them all.
func matched(run string, folders []string) ([]string, error) {
	_, sub, _ := strings.Cut(run, "/")
	pattern, err := regexp.Compile(sub)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range folders {
		if pattern.MatchString(f) {
			out = append(out, f)
		}
	}
	return out, nil
}

// TestAWidePatternNamesMoreThanOnePlugin: only a pattern that names one folder gets a build.
func TestAWidePatternNamesMoreThanOnePlugin(t *testing.T) {
	t.Parallel()
	for run, want := range map[string]int{
		"^TestTheModuleIsBuilt$/^tsc$": 1, "^TestTheModuleIsBuilt$": 2, "TestTheModuleIsBuilt/s": 2, "TestTheModuleIsBuilt/^no$": 0,
	} {
		if got, err := matched(run, []string{"eslint", "tsc"}); err != nil || len(got) != want {
			t.Errorf("%s names %v (%v), want %d", run, got, err, want)
		}
	}
}

// TestTheModuleIsBuilt has one subtest per folder under plugins/, and under -update alone it writes that plugin's
// module. A run whose pattern names more than one plugin, or none, is refused before anything is built.
func TestTheModuleIsBuilt(t *testing.T) {
	if !*update {
		t.Skip("it writes plugin.wasm, and only under -update")
	}
	entries, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	var folders []string
	for _, e := range entries {
		if e.IsDir() {
			folders = append(folders, e.Name())
		}
	}
	named, err := matched(flag.Lookup("test.run").Value.String(), folders)
	if err != nil {
		t.Fatal(err)
	}
	if len(named) != 1 {
		t.Fatalf("the pattern names %d plugins, and one is built in a run: ^TestTheModuleIsBuilt$/^<plugin>$", len(named))
	}
	t.Run(named[0], func(t *testing.T) {
		out, err := exec.Command("sh", filepath.Join(root, "gate", "wasm-update.sh"), named[0]).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Logf("%s", out)
	})
}
