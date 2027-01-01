package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangeNoEntryHoldsIsNamed: a changed value for a rule that no entry of its key holds is not dropped in silence.
func TestAChangeNoEntryHoldsIsNamed(t *testing.T) {
	t.Parallel()
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD013", Target: "markdown", Severity: wire.SeverityError, Rules: []string{"x"}}}
	for name, c := range map[string]wire.RuleChange{
		"another key":  {Rule: "z", Key: "MD001", Target: "markdown", Value: json.RawMessage(`1`)},
		"another rule": {Rule: "z", Key: "MD013", Target: "markdown", Value: json.RawMessage(`1`)},
	} {
		got, err := Markdownlint{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}}, Changed: []wire.RuleChange{c}})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		n := 0
		for _, d := range got.NotDone {
			if d.Rule == "z" && d.What == whatChangeFolder && d.Why == "no entry of "+c.Key+" holds the rule" {
				n++
			} else if d.Rule == "z" {
				n += 100
			}
		}
		if n != 1 {
			t.Errorf("%s: not done = %+v, want the change once", name, got.NotDone)
		}
	}
}

// TestTheEntriesOfAKeyLoseNothing: two entries of one key are one setting of the file, in either order: neither leaving
// one rule out nor its warning takes the other's rule away, and a change for either is named.
func TestTheEntriesOfAKeyLoseNothing(t *testing.T) {
	t.Parallel()
	entry := func(files []string, rule string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD001", Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}, Files: files}
	}
	for order, entries := range map[string][]wire.BuildEntry{
		"one first": {entry(nil, "one"), entry([]string{"docs/**"}, "two")},
		"two first": {entry([]string{"docs/**"}, "two"), entry(nil, "one")},
	} {
		build := func(req wire.BuildRequest) (string, []string) {
			t.Helper()
			req.ToolVersion, req.Packages = "0.23.0", []wire.BuildPackage{{Entries: entries}}
			got, err := Markdownlint{}.Build(req)
			if err != nil {
				t.Fatal(err)
			}
			var named []string
			for _, n := range got.NotDone {
				if n.What != "files" {
					named = append(named, n.Rule+" "+n.What)
				}
			}
			return got.Files[0].Text, named
		}
		text, named := build(wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "two"}}})
		if !strings.Contains(text, "MD001") || !slices.Equal(named, []string{"two leaving out"}) {
			t.Errorf("%s, two left out: %q\n%s", order, named, text)
		}
		text, named = build(wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "two", Level: wire.SetWarn}}})
		if strings.Contains(text, "warning") || !slices.Equal(named, []string{"two " + whatWarn}) {
			t.Errorf("%s, two at warn: %q\n%s", order, named, text)
		}
		_, named = build(wire.BuildRequest{Changed: []wire.RuleChange{{Rule: "one", Key: "MD001", Target: "source", Value: wire.Value("false")}}})
		if !slices.Equal(named, []string{"one " + whatChange}) {
			t.Errorf("%s, a change for one: %q", order, named)
		}
	}
}

// TestARuleTheOrderDecidesIsNotCovered: the built file's keys and the project's are one object, and where a rule's state
// turns on the order they come in there, compare takes the weaker.
func TestARuleTheOrderDecidesIsNotCovered(t *testing.T) {
	t.Parallel()
	const built = `{"default": false, "MD001": true}`
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD001", Target: "source", Severity: wire.SeverityError, Rules: []string{"one"}}}
	for name, own := range map[string]string{
		"a tag off before the rule": `"headings": false, "MD001": true`,
		"a tag on before the rule":  `"headings": true, "MD001": false`,
	} {
		got, err := Markdownlint{}.Compare(wire.CompareRequest{
			ToolVersion: "0.23.0",
			Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Built:       []wire.File{{Path: presetName, Data: wire.Bytes{Data: []byte(built)}}},
			Own:         []wire.File{{Path: ".markdownlint.jsonc", Data: wire.Bytes{Data: []byte(`{"extends": "` + builtPath + `", ` + own + `}`)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		held := slices.DeleteFunc(slices.Clone(got.Lines), func(l wire.CompareLine) bool { return l.Rule != "one" })
		if len(held) != 1 || held[0].Verdict != wire.VerdictWeaker {
			t.Errorf("%s: %+v, unread %+v", name, got.Lines, got.Unread)
		}
	}
}

// TestOptionsAKeyOrderChangesAreNotCovered: where either order of the merged object gives a rule other options, compare
// cannot call it covered.
func TestOptionsAKeyOrderChangesAreNotCovered(t *testing.T) {
	t.Parallel()
	const built = `{"default": false, "MD003": {"style": "atx"}}`
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD003", Target: "source", Severity: wire.SeverityError, Rules: []string{"one"}, Options: wire.Value(`{"style": "atx"}`)}}
	for name, own := range map[string]string{
		"an alias with other options": `"heading-style": {"style": "setext"}, "MD003": {"style": "atx"}`,
		"an alias with none":          `"heading-style": true, "MD003": {"style": "atx"}`,
		"a tag":                       `"headings": true, "MD003": {"style": "atx"}`,
		"the id with other options":   `"heading-style": {"style": "atx"}, "MD003": {"style": "setext"}`,
	} {
		got, err := Markdownlint{}.Compare(wire.CompareRequest{
			ToolVersion: "0.23.0",
			Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Built:       []wire.File{{Path: presetName, Data: wire.Bytes{Data: []byte(built)}}},
			Own:         []wire.File{{Path: ".markdownlint.jsonc", Data: wire.Bytes{Data: []byte(`{"extends": "` + builtPath + `", ` + own + `}`)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		covered := slices.ContainsFunc(got.Lines, func(l wire.CompareLine) bool { return l.Rule == "one" })
		if covered || len(got.Unread) != 1 || !strings.Contains(got.Unread[0].Why, "other options") {
			t.Errorf("%s: %+v, unread %+v", name, got.Lines, got.Unread)
		}
	}
}

// TestAnEntryThatGivesWayIsNamed: of two entries of one key, the on one wins over the off one, and an error over a
// trial, in either order; the rule that gives way is named.
func TestAnEntryThatGivesWayIsNamed(t *testing.T) {
	t.Parallel()
	on := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD001", Target: "source", Severity: wire.SeverityError, Rules: []string{"one"}}}
	off, trial := on, on
	off.Off, off.Rules = true, []string{"two"}
	trial.Trial, trial.Rules = true, []string{"two"}
	for name, c := range map[string]struct {
		entries []wire.BuildEntry
		what    string
	}{
		"off first":   {[]wire.BuildEntry{off, on}, whatEntry},
		"off last":    {[]wire.BuildEntry{on, off}, whatEntry},
		"trial first": {[]wire.BuildEntry{trial, on}, whatWarn},
		"trial last":  {[]wire.BuildEntry{on, trial}, whatWarn},
	} {
		got, err := Markdownlint{}.Build(wire.BuildRequest{ToolVersion: "0.23.0", Packages: []wire.BuildPackage{{Entries: c.entries}}})
		if err != nil {
			t.Fatal(err)
		}
		var named []string
		for _, n := range got.NotDone {
			named = append(named, n.Rule+" "+n.What)
		}
		if text := got.Files[0].Text; !strings.Contains(text, `"MD001": true`) || !slices.Equal(named, []string{"two " + c.what}) {
			t.Errorf("%s: %q\n%s", name, named, text)
		}
	}
}
