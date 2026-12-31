package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// nulls is each key an override of the built file switches off, after that override's files.
func nulls(t *testing.T, text string) []string {
	t.Helper()
	var config struct{ Overrides []map[string]any }
	_, body, _ := strings.Cut(text, "export default ")
	if err := json.Unmarshal([]byte(strings.TrimSuffix(body, ";\n")), &config); err != nil {
		t.Fatalf("%v:\n%s", err, text)
	}
	var out []string
	for _, one := range config.Overrides {
		files, _ := json.Marshal(one["files"])
		rules, _ := one["rules"].(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(rules)) {
			if rules[key] == nil {
				out = append(out, string(files)+" "+key)
			}
		}
		if one[directives] == false {
			out = append(out, string(files)+" "+directives)
		}
	}
	return out
}

func missedBy(got wire.BuildResponse) []string {
	var out []string
	for _, d := range got.NotDone {
		out = append(out, d.Rule+" "+strings.Join(d.Folders, ","))
	}
	slices.Sort(out)
	return out
}

// TestAKeyInTwoSetsOfFilesStaysOn: a key can stand in several sets of files, for another rule in each. It is switched
// off only where none of them holds it, and a rule that wanted out, or lost its setting, is in not_done.
func TestAKeyInTwoSetsOfFilesStaysOn(t *testing.T) {
	entry := func(key, rule, value string, files ...string) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}, Files: files}
		if value != "" {
			e.Value = wire.Value(value)
		}
		return e
	}
	exempting := func(e wire.BuildEntry) wire.BuildEntry {
		e.Exempt = []string{"theme/x/**"}
		return e
	}
	const hex, css, theme = "color-no-hex", "**/*.css", "theme/**"
	part, whole := disallowed+":b", entry(disallowed, "r.w", `{"top":["0"]}`, css)
	left := func(rule, folder string) []wire.RuleLeftOut {
		return []wire.RuleLeftOut{{Rule: rule, Folders: []string{folder}}}
	}
	for _, c := range []struct {
		name          string
		req           wire.BuildRequest
		entries       []wire.BuildEntry
		nulls, missed []string
	}{
		{"left out of one set", wire.BuildRequest{LeftOut: left("r1", "theme/old")},
			[]wire.BuildEntry{entry(hex, "r1", "", css), entry(hex, "r2", "", theme)}, nil, []string{"r1 theme/old"}},
		{"at report in one set", wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "r1", Level: wire.SetReport, Folders: []string{"theme/old"}}}},
			[]wire.BuildEntry{entry(hex, "r1", "", css), entry(hex, "r2", "", theme)}, nil, []string{"r1 theme/old"}},
		{"exempt files of one set", wire.BuildRequest{},
			[]wire.BuildEntry{entry(hex, "r1", "", css), exempting(entry(hex, "r2", "", theme))}, nil, []string{"r2 "}},
		{"a whole setting beside a part", wire.BuildRequest{LeftOut: left("r.w", "lib/old")},
			[]wire.BuildEntry{whole, entry(part, "r.b", `{"color":["red"]}`, theme)}, nil, []string{"r.w ", "r.w lib/old"}},
		{"left out of every file, on in some", wire.BuildRequest{LeftOut: left("r0", "legacy")},
			[]wire.BuildEntry{entry(hex, "r0", ""), entry(hex, "r2", "", theme)}, nil, []string{"r0 legacy"}},
		{"left out of the whole package, on in some", wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r0"}}},
			[]wire.BuildEntry{entry(hex, "r0", ""), entry(hex, "r2", "", theme)}, nil, nil},
		{"a warning in a folder takes the place of another rule's error", wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "r0", Level: wire.SetWarn, Folders: []string{"legacy"}}}},
			[]wire.BuildEntry{entry(hex, "r0", ""), entry(hex, "r2", "", theme)}, nil, []string{"r2 legacy"}},
		{"the directives setting left out of every file", wire.BuildRequest{LeftOut: left("r0", "legacy")},
			[]wire.BuildEntry{entry(directives, "r0", ""), entry(directives, "r2", "", theme)}, nil, []string{"r0 legacy"}},
		{"the directives setting in exempt files", wire.BuildRequest{},
			[]wire.BuildEntry{entry(directives, "r1", "", css), exempting(entry(directives, "r2", "", theme))}, nil, []string{"r2 "}},
		{"left out of some files, on in every", wire.BuildRequest{LeftOut: left("r2", "theme/old")},
			[]wire.BuildEntry{entry(hex, "r0", ""), entry(hex, "r2", "", theme)}, nil, []string{"r2 theme/old"}},
		{"off below the folder that another set held it in", wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r0", Folders: []string{"lib"}}, {Rule: "r2", Folders: []string{"lib/sub"}}}},
			[]wire.BuildEntry{entry(hex, "r0", ""), entry(hex, "r2", "", theme)},
			[]string{`["lib/sub/**"] ` + hex, `["lib/sub/**"] ` + hex}, []string{"r0 lib"}},
		{"exempt files take every file's value over another set's", wire.BuildRequest{},
			[]wire.BuildEntry{entry("color-named", "r0", `"never"`), entry("color-named", "r1", `"always-where-possible"`, theme),
				exempting(entry("color-named", "r2", `"never"`, "lib/**"))}, nil, []string{"r1 "}},
		{"one set alone is switched off", wire.BuildRequest{LeftOut: left("r2", "theme/old")},
			[]wire.BuildEntry{entry(hex, "r2", "", theme)}, []string{`["theme/old/**"] ` + hex}, nil},
	} {
		c.req.Packages = []wire.BuildPackage{{Entries: c.entries}}
		got, err := Stylelint{}.Build(c.req)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if off, missed := nulls(t, got.Files[0].Text), missedBy(got); !slices.Equal(off, c.nulls) || !slices.Equal(missed, c.missed) {
			t.Errorf("%s:\noff %q, want %q\nnot done %q, want %q\n%s", c.name, off, c.nulls, missed, c.missed, got.Files[0].Text)
		}
	}
}

// TestPartsAreJoinedAsTheyStand: whether two parts can be one setting is asked of them as the project's decisions leave
// them in the package's folder.
func TestPartsAreJoinedAsTheyStand(t *testing.T) {
	part := func(name, value string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: disallowed + ":" + name, Target: "source", Severity: wire.SeverityError,
			Rules: []string{"r." + name}, Value: wire.Value(value)}, Files: files}
	}
	x, y := `{"margin":["x"]}`, `{"margin":["y"]}`
	for _, c := range []struct {
		name          string
		req           wire.BuildRequest
		entries       []wire.BuildEntry
		marks, missed []string
	}{
		{"a changed value makes two parts clash", wire.BuildRequest{Changed: []wire.RuleChange{{Rule: "r.a", Key: disallowed + ":a", Target: "source", Value: wire.Value(y)}}},
			[]wire.BuildEntry{part("a", x), part("b", x, "theme/**")},
			[]string{"r.a/a: margin", "theme/** r.a/a: margin"}, []string{"r.b "}},
		{"a part left out of the package clashes with nothing", wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r.a"}}},
			[]wire.BuildEntry{part("a", x), part("b", y, "theme/**")},
			[]string{"theme/** r.b/b: margin"}, nil},
		{"a set left out of the package overlaps nothing", wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r.b"}}},
			[]wire.BuildEntry{part("a", x, "theme/**"), part("b", y, "lib/**")},
			[]string{"theme/** r.a/a: margin"}, nil},
	} {
		c.req.Packages = []wire.BuildPackage{{Entries: c.entries}}
		got, err := Stylelint{}.Build(c.req)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(got.Files) == 0 {
			t.Errorf("%s: no file, not done %q", c.name, missedBy(got))
			continue
		}
		if written, missed := marks(t, got.Files[0].Text), missedBy(got); !slices.Equal(written, c.marks) || !slices.Equal(missed, c.missed) {
			t.Errorf("%s:\nwritten %q, want %q\nnot done %q, want %q", c.name, written, c.marks, missed, c.missed)
		}
	}
}

// TestAFolderWithNoConfigIsDoneWhereTheOneAboveSwitchesOff: a folder with no rule of its own is read with the config
// above it, and a rule that config switches off there is not in not_done. One it still reads there is.
func TestAFolderWithNoConfigIsDoneWhereTheOneAboveSwitchesOff(t *testing.T) {
	entry := func(key, rule string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}, Files: files}
	}
	scoped := entry("color-no-hex", "r1", "**/*.css")
	got, err := Stylelint{}.Build(wire.BuildRequest{
		LeftOut: []wire.RuleLeftOut{{Rule: "r1", Folders: []string{"lib"}}},
		Packages: []wire.BuildPackage{
			{Entries: []wire.BuildEntry{scoped, entry("length-zero-no-unit", "r2")}},
			{Folder: "lib", Entries: []wire.BuildEntry{scoped}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if off, want := nulls(t, got.Files[0].Text), []string{`["lib/**"] color-no-hex`}; !slices.Equal(off, want) {
		t.Fatalf("off %q, want %q\n%s", off, want, got.Files[0].Text)
	}
	if missed, want := missedBy(got), []string{"r2 lib"}; !slices.Equal(missed, want) {
		t.Errorf("not done %q, want %q", missed, want)
	}
}

// TestTwoSetsWithOneKeyAndTwoSettingsAreSaid: the later set's override holds in the files of both, so the rules of the
// earlier one are not done where its setting is another.
func TestTwoSetsWithOneKeyAndTwoSettingsAreSaid(t *testing.T) {
	entry := func(key, rule, value, files string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError,
			Rules: []string{rule}, Value: wire.Value(value)}, Files: []string{files}}
	}
	const hex, css, theme = "color-no-hex", "**/*.css", "theme/**"
	warn := func(rule string) []wire.RuleLevel {
		return []wire.RuleLevel{{Rule: rule, Level: wire.SetWarn}}
	}
	for _, c := range []struct {
		name    string
		level   []wire.RuleLevel
		entries []wire.BuildEntry
		missed  []string
	}{
		{"the later set at warning", warn("r2"), []wire.BuildEntry{entry(hex, "r1", "", css), entry(hex, "r2", "", theme)}, []string{"r1 "}},
		{"the earlier set at warning", warn("r1"), []wire.BuildEntry{entry(hex, "r1", "", css), entry(hex, "r2", "", theme)}, []string{"r1 "}},
		{"both at warning", append(warn("r1"), warn("r2")...), []wire.BuildEntry{entry(hex, "r1", "", css), entry(hex, "r2", "", theme)}, nil},
		{"two values", nil, []wire.BuildEntry{entry("color-named", "r1", `"never"`, css), entry("color-named", "r2", `"always-where-possible"`, theme)}, []string{"r1 "}},
		{"the directives setting", warn("r2"), []wire.BuildEntry{entry(directives, "r1", "", css), entry(directives, "r2", "", theme)}, []string{"r1 "}},
	} {
		got, err := Stylelint{}.Build(wire.BuildRequest{Level: c.level, Packages: []wire.BuildPackage{{Entries: c.entries}}})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if missed := missedBy(got); !slices.Equal(missed, c.missed) {
			t.Errorf("%s: not done %q, want %q\n%s", c.name, missed, c.missed, got.Files[0].Text)
		}
	}
}
