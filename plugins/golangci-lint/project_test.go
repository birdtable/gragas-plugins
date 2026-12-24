package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestProjectDecisions is build and compare on what a project decided, of a repository with a package below its root.
func TestProjectDecisions(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key string, options string, rules ...string) scopedEntry {
		e := scopedEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: "error", Rules: rules}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	packages := []packageEntries{{Folder: "services/api", Entries: []scopedEntry{
		entry("errcheck", "", "errors", "resources"),
		entry("lll", `{"line-length":120}`, "lines"),
		entry("unused", "", "dead"),
	}}}
	req := buildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    packages,
		LeftOut:     []decision{{Rule: "errors"}, {Rule: "dead"}, {Rule: "lines", Folders: []string{"services/api/gen"}}},
	}
	built, err := p.build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := built.Files[0].Text
	for _, want := range []string{
		`"errcheck"`,              // two rules share it and one is left out
		`"disable":["unused"]`,    // a standard linter runs unless it is disabled
		`(?:services/api/.*)`,     // the linters are held to the package's folder
		`(?:services/api/gen/.*)`, // the folder the project left out
		`"path-except":`, `"path":`,
	} {
		if !strings.Contains(strings.ReplaceAll(text, " ", ""), want) {
			t.Errorf("the built file lacks %s:\n%s", want, text)
		}
	}
	if len(built.NotDone) != 1 || built.NotDone[0].Rule != "errors" {
		t.Errorf("not_done = %+v, want errors alone", built.NotDone)
	}

	// The project's own word on a linter stays, and the file never names it in both lists.
	req.Own = []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte("linters:\n  disable: [lll]\n  enable: [unused]\n")}}}
	flipped, err := p.build(req)
	if err != nil {
		t.Fatalf("build with the project's own lists: %v", err)
	}
	both := strings.ReplaceAll(flipped.Files[0].Text, " ", "")
	if !strings.Contains(both, `"disable":["lll"]`) || !strings.Contains(both, `"enable":["errcheck","unused"]`) {
		t.Errorf("the lists are not the project's:\n%s", flipped.Files[0].Text)
	}

	own := "linters:\n  settings:\n    lll:\n      line-length: 160\n"
	stricterOwn := "linters:\n  settings:\n    lll:\n      line-length: 100\n"
	for _, c := range []struct{ own, verdict, looser string }{
		{own, verdictWeaker, "theirs"},
		{stricterOwn, verdictStricter, "ours"},
	} {
		file := wire.File{Path: "project.yml", Data: wire.Bytes{Data: []byte(c.own)}}
		req.Own = []wire.File{file}
		after, err := p.build(req)
		if err != nil {
			t.Fatalf("build with the project's own value: %v", err)
		}
		got, err := p.compare(compareRequest{
			Packages: packages,
			Built:    []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(text)}}},
			Own:      []wire.File{file},
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+l.Verdict+" "+l.Looser+" "+strconv.Itoa(l.Line))
		}
		if want := "lines " + c.verdict + " " + c.looser + " 4"; !slices.Equal(said, []string{want}) {
			t.Errorf("compare = %q, want %q; unread %+v", said, want, got.Unread)
		}
		if !strings.Contains(after.Files[0].Text, "line-length") {
			t.Errorf("the built file lost the setting:\n%s", after.Files[0].Text)
		}
	}
}
