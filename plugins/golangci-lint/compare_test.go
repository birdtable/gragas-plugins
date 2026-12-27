package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// asGragasGives is the path gragas gives compare the built file at.
const asGragasGives = ".gragas/presets/golangci-lint/" + mergeFile

// TestCompareNeverHoldsALooserLine: each of these lines of a project's own file takes something from the entries, or
// may. Built with the line in it, compare answers it as weaker, lists it as unread, or names a rule as missing; or
// build refuses the line.
func TestCompareNeverHoldsALooserLine(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	var entries []wire.BuildEntry
	for key, options := range map[string]string{
		"depguard":    `{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"use io"}]}}}`,
		"errcheck":    `{"check-blank":true}`,
		"forbidigo":   `{"forbid":[{"pattern":"^print$","msg":"no"}]}`,
		"govet":       "",
		"revive":      `{"rules":[{"name":"exported"}]}`,
		"staticcheck": "",
	} {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: "error", Rules: []string{key}}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		entries = append(entries, e)
	}
	packages := []wire.BuildPackage{{Entries: entries}}
	for _, own := range []string{
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"text":"x"}]}}}`,
		`{"Linters":{"Exclusions":{"Rules":[{"Linters":["ErrCheck"],"source":"x"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"text":"x"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path-except":"^a/"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path":".*"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["gosimple"]}]}}}`,
		`{"linters":{"exclusions":{"paths":["."]}}}`,
		`{"linters":{"exclusions":{"paths-except":["^a/"]}}}`,
		`{"linters":{"exclusions":{"presets":["std-error-handling"]}}}`,
		`{"linters":{"exclusions":{"rules":{"path":"^a/"}}}}`,
		`{"linters.exclusions.rules":[{"linters":["errcheck"]}]}`,
		`{"linters":{"exclusions":{"generated":"lax"}}}`,
		`{"Linters.Exclusions.Generated":"strict"}`,
		`{"linters":{"settings":{"errcheck":{"check-blank":false}}}}`,
		`{"linters":{"settings":{"depguard":null}}}`,
		`{"linters":{"settings":null}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"files":["!$all"]}}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main.files":["!$all"]}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"allow":["io/ioutil"]}}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"Main.Allow":["io/ioutil"]}}}}}`,
		`{"Linters.Settings.depguard.rules.MAIN.list-mode":"lax"}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"fine"}]}}}}}}`,
		`{"linters":{"settings":{"forbidigo":{"forbid":[{"pattern":"^print$","msg":"x"}]}}}}`,
		`{"linters":{"settings":{"forbidigo":{"forbid":[{"Pattern":"^print$","msg":"x"}]}}}}`,
		`{"linters":{"settings":{"revive":{"rules":[{"name":"exported","disabled":true}]}}}}`,
		`{"linters":{"settings":{"revive":{"rules":[{"Name":"exported","Disabled":true}]}}}}`,
		`{"linters":{"settings":{"govet":{"disable":["printf"]}}}}`,
		`{"linters":{"disable":["errcheck"]}}`,
		`{"Linters":{"Disable":["ErrCheck"]}}`,
		`{"linters.disable":["errcheck"]}`,
		`{"linters":{"disable":"errcheck"}}`,
		`{"Linters.Disable":"govet,errcheck"}`,
		`{"linters":{"disable":["govet"]}}`,
		`{"linters":{"disable":["Stylecheck"]}}`,
		`{"linters":{"fast-only":true}}`,
		`{"linters":{"Fast-Only":"true"}}`,
		`{"linters":{"default":"none"}}`,
		`{"Linters.Default":"Fast"}`,
		`{"linters":{"enable":null}}`,
		`{"linters":{"enable":"gocritic"}}`,
		`{"severity":{"rules":[{"linters":["errcheck"],"severity":"info"}]}}`,
		`{"severity":{"default":"info"}}`,
		`{"issues":{"new":true}}`,
		`{"issues":{"new-from-rev":"HEAD~1"}}`,
		`{"issues.new-from-merge-base":"main"}`,
		`{"Issues":{"New-From-Patch":"p.diff"}}`,
		`{"run":{"tests":false}}`,
		`{"run.tests":"false"}`,
		`{"issues":{"max-issues-per-linter":1}}`,
		`{"issues.max-same-issues":1}`,
		`{"Issues":{"Uniq-By-Line":true}}`,
		`{"issues":{"uniq-by-line":null}}`,
		"run:\n  build-tags: &t [a]\nissues:\n  other: *t\n",
	} {
		file := []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(own)}}}
		built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Packages: packages, Own: file,
			Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}})
		if err != nil {
			continue
		}
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Own: file,
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}})
		if err != nil {
			t.Errorf("%s: %v", own, err)
			continue
		}
		held := len(got.Unread) == 0 && len(got.Missing) == 0
		var said []wire.Verdict
		for _, l := range got.Lines {
			said = append(said, l.Verdict)
			held = held && l.Verdict != wire.VerdictWeaker
		}
		if held {
			t.Errorf("%s: compare = %q, nothing weaker and nothing unread", own, said)
		}
	}
}
