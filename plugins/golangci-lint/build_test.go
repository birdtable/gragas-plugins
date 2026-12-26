package main

import (
	"reflect"
	"slices"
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
	} {
		t.Run(c.name, func(t *testing.T) {
			config := c.config
			if config == "" {
				config = noConfig
			}
			read := wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: c.file, Data: wire.Bytes{Data: []byte(c.text)}}}}
			got, err := newTest(t).Findings(wire.FindingsRequest{
				Gathered: wire.Gathered{ToolVersion: "2.15.0", Scratch: "/scratch", Config: []wire.Config{cfg(".golangci.yml", config)}, Have: []wire.Result{read, ran(1, 0, "")}},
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

// TestEveryRuleOfAnEntryThatIsNotDoneIsNamed: what cannot be done for an entry of two rules stands in not_done under
// each, whichever step finds it. Planted failure: the entry's first rule named alone.
func TestEveryRuleOfAnEntryThatIsNotDoneIsNamed(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(options string, files, exempt []string, rules ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "funlen", Target: "source", Severity: "error", Rules: rules, Options: []byte(options)}, Files: files, Exempt: exempt}
	}
	got, err := p.Build(wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages: []wire.BuildPackage{
			{Folder: "", Entries: []wire.BuildEntry{entry(`{"lines":80}`, nil, nil, "a", "b")}},
			{Folder: "sub", Entries: []wire.BuildEntry{entry(`{"lines":60}`, []string{"other/*.go"}, []string{"sub/gen/**"}, "c", "d")}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	named := map[string][]string{}
	for _, n := range got.NotDone {
		named[n.What] = append(named[n.What], n.Rule)
	}
	want := map[string][]string{"change-folder": {"a", "b", "c", "d"}, "files": {"c", "d"}, "exempt": {"c", "d"}}
	for what := range named {
		slices.Sort(named[what])
	}
	if !reflect.DeepEqual(named, want) {
		t.Errorf("not done = %v, want %v", named, want)
	}
}
