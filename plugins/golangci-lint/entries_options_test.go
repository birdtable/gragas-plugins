package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// shown is the entries as key=on|off and, where they have options, the options.
func shown(t *testing.T, have []wire.Result, config string) string {
	t.Helper()
	r, err := newTest(t).Entries(wire.EntriesRequest{Gathered: gathered(have, cfg(".golangci.yml", config)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range r.Entries {
		s := e.Key + "=off"
		if e.On {
			s = e.Key + "=on"
		}
		if e.Options != nil {
			s += " " + string(e.Options)
		}
		out = append(out, s)
	}
	return strings.Join(out, "\n")
}

// A linter is one entry and holds its settings block, with a run and with none, so a deny or forbid row that a config
// lost is a difference of that entry.
func TestAnEntryHoldsItsLintersSettings(t *testing.T) {
	const config = "linters:\n  enable: [depguard, forbidigo]\n  settings:\n    Depguard:\n      rules:\n        main:\n          deny:\n            - {Pkg: io/ioutil, desc: old}\n    forbidigo:\n      forbid: [{pattern: ^print$}]\n"
	want := `depguard=on {"rules":{"main":{"deny":[{"desc":"old","pkg":"io/ioutil"}]}}}` + "\n" +
		`forbidigo=on {"forbid":[{"pattern":"^print$"}]}`
	if got := shown(t, nil, config); got != want {
		t.Errorf("with no run:\n%s\nwant\n%s", got, want)
	}
	run := wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(`{"Enabled":[{"Name":"depguard"},{"Name":"forbidigo"}]}`)}, Exit: new(int), Files: []wire.File{}}
	if got := shown(t, []wire.Result{run, noFormatters()}, config); got != want {
		t.Errorf("with a run:\n%s\nwant\n%s", got, want)
	}
}

// A dotted key is read as the tool reads it, so it hides no row.
func TestSettingsWrittenByADottedKeyAreInTheOptions(t *testing.T) {
	got := shown(t, nil, "linters:\n  enable: [depguard]\nlinters.settings.depguard.rules.Main.deny: [{pkg: unsafe}]\n")
	if want := `depguard=on {"rules":{"main":{"deny":[{"pkg":"unsafe"}]}}}`; got != want {
		t.Errorf("entries\n%s\nwant\n%s", got, want)
	}
}

// With no run, a linter that is disabled and has a settings block is one entry, off.
func TestADisabledLinterWithSettingsIsOff(t *testing.T) {
	got := shown(t, nil, "linters:\n  enable: [govet]\n  disable: [revive]\n  settings:\n    revive:\n      rules: []\n")
	if want := "govet=on\n" + `revive=off {"rules":[]}`; got != want {
		t.Errorf("entries\n%s\nwant\n%s", got, want)
	}
	got = shown(t, nil, "linters:\n  enable: [govet]\n  disable: [revive]\nlinters.settings.revive.rules: []\n")
	if want := "govet=on\n" + `revive=off {"rules":[]}`; got != want {
		t.Errorf("a dotted block: entries\n%s\nwant\n%s", got, want)
	}
}
