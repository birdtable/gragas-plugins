package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// syncpack has one file for the whole workspace, so whatever a folder gets beyond what it asked for is said in
// not_done: one line for each code, with the folder by name and the code in why.
func TestASpillIsSaidByFolderAndCode(t *testing.T) {
	const (
		differs = "DiffersToHighestOrLowestSemver"
		pinned  = "DiffersToPin"
		pin     = "RefuseToPinLocal"
		snap    = "RefuseToSnapLocal"
	)
	entry := func(key, rule string, severity wire.Severity) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: severity, Rules: []string{rule}}}
	}
	off := func(key, rule string) wire.BuildEntry {
		e := entry(key, rule, wire.SeverityError)
		e.Off = true
		return e
	}
	in := func(folder string, entries ...wire.BuildEntry) wire.BuildPackage {
		return wire.BuildPackage{Folder: folder, Entries: entries}
	}
	for _, c := range []struct {
		name     string
		packages []wire.BuildPackage
		// want is a line for each spill: the folder, the rule and the code.
		want []string
	}{
		{"two packages that ask for other codes", []wire.BuildPackage{
			in("a", entry(differs, "one", wire.SeverityError)),
			in("b", entry(pinned, "two", wire.SeverityError)),
		}, []string{"a two " + pinned, "b one " + differs}},
		{"a suspect code at warn beside another package's at error", []wire.BuildPackage{
			in("a", entry(pin, "one", wire.SeverityError)),
			in("b", entry(pin, "two", wire.SeverityWarning)),
		}, []string{"b two " + pin}},
		{"two suspect codes in one package, at error and at warn", []wire.BuildPackage{
			in("a", entry(pin, "one", wire.SeverityError), entry(snap, "two", wire.SeverityWarning)),
		}, []string{"a two " + snap}},
		{"off in one package and asked in another", []wire.BuildPackage{
			in("a", entry(differs, "one", wire.SeverityError)),
			in("b", off(differs, "two")),
		}, []string{"b one " + differs}},
		{"off and asked by none", []wire.BuildPackage{
			in("a", off(differs, "one")),
		}, []string{"a one " + differs}},
		{"two packages that ask the same", []wire.BuildPackage{
			in("a", entry(differs, "one", wire.SeverityError)),
			in("b", entry(differs, "one", wire.SeverityError)),
		}, nil},
	} {
		out, err := Syncpack{}.Build(wire.BuildRequest{ToolVersion: "15.5.0", Packages: c.packages})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got []string
		for _, row := range out.NotDone {
			for _, code := range codes {
				if slices.Contains(strings.Fields(row.Why), code) {
					got = append(got, strings.Join(row.Folders, ",")+" "+row.Rule+" "+code)
				}
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: lines %q, want %q", c.name, got, c.want)
		}
	}
}
