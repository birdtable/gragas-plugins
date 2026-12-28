package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestPreparePlacesEveryToolTestsTool: with no tool named, gate/ci-prepare.sh places the tool of every
// plugin that has a tool_test.go, each by its own tools.yaml row, and refuses one without a row before it
// fetches anything. go is a fake here, whose go tool names a fake hatch, which writes down what it was asked to run
// and the GOTOOLCHAIN it got: the pinned one, not the caller's.
func TestPreparePlacesEveryToolTestsTool(t *testing.T) {
	mark := filepath.Join(t.TempDir(), "ran")
	fakes := t.TempDir()
	for name, fake := range map[string]string{
		"go":    "if [ \"$1\" = env ]; then echo \"$2\"; else echo '" + filepath.ToSlash(filepath.Join(fakes, "hatch")) + "'; fi\n",
		"hatch": "echo \"$GOTOOLCHAIN $@\" >>'" + filepath.ToSlash(mark) + "'\n",
	} {
		if err := os.WriteFile(filepath.Join(fakes, name), []byte("#!/bin/sh\n"+fake), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("PATH", fakes+string(os.PathListSeparator)+os.Getenv("PATH"))
	files := map[string]string{
		"tools.yaml":               "tools:\n  - id: old\n  - id: new\n  - id: unused\n",
		"plugins/old/tool_test.go": "x",
		"plugins/new/tool_test.go": "x",
		"plugins/plain/main.go":    "x",
	}
	for _, f := range []string{"gate/ci-prepare.sh", "gate/hatch.sh", "gate/go-tool.sh", "gate/read-pins.sh", "gate/pins.conf"} {
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(f)))
		if err != nil {
			t.Fatal(err)
		}
		files[f] = string(b)
	}
	root := tree(t, files)
	if _, err := run(root, nil, "sh", "gate/ci-prepare.sh"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(mark)
	if err != nil || !strings.HasSuffix(string(got), "--platform GOOS/GOARCH new old\n") {
		t.Fatalf("hatch ran %q %v, want one fetch of new and old", got, err)
	}
	if pin, err := pinOf(root, "GOTOOLCHAIN"); err != nil || !strings.HasPrefix(string(got), pin+" tools fetch ") {
		t.Fatalf("hatch ran %q, want it under the pinned GOTOOLCHAIN %q %v", got, pin, err)
	}

	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	files["tools.yaml"] = "tools:\n  - id: old\n  - id: newer\n"
	out, err := run(tree(t, files), nil, "sh", "gate/ci-prepare.sh")
	if err == nil || !strings.Contains(out, "plugins/new has a tool_test.go and tools.yaml has no row new") {
		t.Fatalf("got %q %v, want the refusal of new", out, err)
	}
	if got, err := os.ReadFile(mark); err == nil {
		t.Fatalf("hatch ran %q, want nothing", got)
	}
}
