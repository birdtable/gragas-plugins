package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAFileTheBuildLeavesOutDidNotRun: the tool does not read a file whose build line or name leaves it out of the
// build, and prints nothing for it, so a run that names one is not a clean one. The system of the run is not known to
// the plugin, so a line or a name that turns on it is refused too.
func TestAFileTheBuildLeavesOutDidNotRun(t *testing.T) {
	const plain = "package a\n"
	line := func(expr string) string { return "// Copyright.\n\n//go:build " + expr + "\n\npackage a\n" }
	for _, c := range []struct {
		name, file, text, config string
		ran                      bool
	}{
		{"no build line", "a/x.go", plain, "", true},
		{"an unset tag", "a/x.go", line("integration"), "", false},
		{"a set tag", "a/x.go", line("integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, true},
		{"a set tag, written as one string", "a/x.go", line("e2e && integration"), `{"version":"2","Run":{"Build-Tags":"integration,e2e"}}`, true},
		{"a tag turned down that is unset", "a/x.go", line("!integration"), "", true},
		{"a tag turned down that is set", "a/x.go", line("!integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, false},
		{"ignore", "a/x.go", line("ignore"), "", false},
		{"a system", "a/x.go", line("linux"), "", false},
		{"a system turned down", "a/x.go", line("!windows"), "", false},
		{"a system or a set tag", "a/x.go", line("linux || integration"), `{"version":"2","run":{"build-tags":["integration"]}}`, true},
		{"an old line", "a/x.go", "// +build integration\n\npackage a\n", "", false},
		{"after a block comment", "a/x.go", "/*\nCopyright.\n*/\n\n//go:build integration\n\npackage a\n", "", false},
		{"a line below the package clause", "a/x.go", "package a\n\n//go:build integration\n", "", true},
		{"a line that does not parse", "a/x.go", line("&&"), "", false},
		{"a windows name", "a/x_windows.go", plain, "", false},
		{"an arch test name", "a/x_arm64_test.go", plain, "", false},
		{"a name that is a system alone", "a/windows.go", plain, "", true},
		{"a windows name, the tag set", "a/x_windows.go", plain, `{"version":"2","run":{"build-tags":["windows"]}}`, true},
		{"a test file", "a/x_test.go", plain, "", true},
		{"a test file with tests off", "a/x_test.go", plain, `{"version":"2","run":{"tests":false}}`, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := c.config
			if config == "" {
				config = noConfig
			}
			read := wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: c.file, Data: wire.Bytes{Data: []byte(c.text)}}}}
			got, err := newTest(t).Findings(wire.FindingsRequest{
				Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Config: []wire.Config{cfg("golangci.json", config)}, Have: []wire.Result{read, ran(1, 0, "")}},
				Fixtures: []string{c.file},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || !c.ran && !strings.HasPrefix(got.Why, c.file+": ") {
				t.Fatalf("ran %v (%q), want %v", got.Ran, got.Why, c.ran)
			}
		})
	}
}

// TestANamedFileThatWasNotReadDidNotRun: with no bytes its build line cannot be judged.
func TestANamedFileThatWasNotReadDidNotRun(t *testing.T) {
	got, err := newTest(t).Findings(wire.FindingsRequest{
		Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Have: []wire.Result{ran(0, 0, "")}},
		Fixtures: []string{"a/x.go"},
	})
	if err != nil || got.Ran || !strings.HasPrefix(got.Why, "a/x.go: ") {
		t.Fatalf("%+v %v", got, err)
	}
}
