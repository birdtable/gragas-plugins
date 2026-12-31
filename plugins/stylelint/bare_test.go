package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareGivesAnotherNumberAsTheValue: where the value alone differs, each side is the value, which a project can
// keep; where severity or options differ too, or a line switches the rule off, both sides stay whole. Risk: a project
// is never offered to keep its own number, or is offered one that is not all that differs.
func TestCompareGivesAnotherNumberAsTheValue(t *testing.T) {
	print := `{"rules":{"max-nesting-depth":[5],"number-max-precision":[5,{"severity":"warning"}],` +
		`"max-empty-lines":[3,{"ignore":["comments"]}],"selector-max-id":null}}`
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{
			preset("max-nesting-depth", "3", "number"),
			preset("number-max-precision", "4", "severity-too"),
			preset("max-empty-lines", "1", "options-too"),
			preset("selector-max-id", "1", "off"),
		}}},
		Own:     []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Results: []wire.Result{ran(0, print, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict)+" "+string(l.Ours)+" "+string(l.Theirs))
	}
	want := []string{
		`number weaker 3 5`,
		`severity-too weaker {"severity":"error","value":4} {"severity":"warning","value":5}`,
		`options-too weaker {"severity":"error","value":1} {"options":{"ignore":["comments"]},"severity":"error","value":3}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// TestCompareGivesANumberSetForAFolderAsTheValue: an override whose patterns name whole folders is said by the line's
// folders, so its number is the value; one for some of a folder's files keeps its patterns. Risk: a project is not
// offered to keep a folder's number, or keeps it for files its line never named.
func TestCompareGivesANumberSetForAFolderAsTheValue(t *testing.T) {
	config := `{"rules":{"max-nesting-depth":3},"overrides":[{"files":["old/**"],"rules":{"max-nesting-depth":5}},` +
		`{"files":["new/**/*.scss"],"rules":{"max-nesting-depth":6}}]}`
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("max-nesting-depth", "3", "number")}}},
		Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(config)}}},
		Results:     []wire.Result{ran(0, `{"rules":{"max-nesting-depth":[3]}}`, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, fmt.Sprint(l.Folders)+" "+string(l.Verdict)+" "+string(l.Ours)+" "+string(l.Theirs))
	}
	want := []string{
		`[old] weaker 3 5`,
		`[new] weaker {"severity":"error","value":3} {"files":["new/**/*.scss"],"severity":"error","value":6}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q\nunread %v unseen %v", got, want, out.Unread, out.Unseen)
	}
}

// TestCompareRecordsAWidenedOverrideAnew: gragas records a line with a number by its text and theirs, and one without by
// its folders and theirs. Risk: an override is widened to another folder and the record still holds.
func TestCompareRecordsAWidenedOverrideAnew(t *testing.T) {
	recorded := func(files string) []string {
		t.Helper()
		config := "{\n  \"rules\": {\"max-nesting-depth\": 3},\n  \"overrides\": [\n    {\n      \"files\": [" + files +
			"],\n      \"rules\": {\"max-nesting-depth\": 5}\n    }\n  ]\n}\n"
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("max-nesting-depth", "3", "number")}}},
			Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(config)}}},
			Results:     []wire.Result{ran(0, `{"rules":{"max-nesting-depth":[3]}}`, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			if l.Line > 0 {
				got = append(got, strings.Split(config, "\n")[l.Line-1]+" "+string(l.Theirs))
				continue
			}
			for _, folder := range l.Folders {
				got = append(got, folder+" "+string(l.Theirs))
			}
		}
		return got
	}
	was, is := recorded(`"old/**"`), recorded(`"old/**", "src/**"`)
	if len(was) == 0 || !slices.ContainsFunc(is, func(line string) bool { return !slices.Contains(was, line) }) {
		t.Errorf("recorded %q, and widened %q: nothing is new", was, is)
	}
}

// TestCompareNamesTheFolderOfAPackagesOverrideFromTheRoot: Stylelint reads a pattern from the config's folder. Risk: a
// project keeps its number for a folder of the root that is not the one its config names.
func TestCompareNamesTheFolderOfAPackagesOverrideFromTheRoot(t *testing.T) {
	config := "// mine\nexport default {\n  \"rules\": {\"max-nesting-depth\": [3]},\n" +
		"  \"overrides\": [{\"files\": [\"old/**\"], \"rules\": {\"max-nesting-depth\": [5]}}]\n};\n"
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "apps/web", Entries: []wire.BuildEntry{preset("max-nesting-depth", "3", "number")}}},
		Own:         []wire.File{{Path: "apps/web/" + builtName, Data: wire.Bytes{Data: []byte(config)}}},
		Results:     []wire.Result{ran(0, `{"rules":{"max-nesting-depth":[3]}}`, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, fmt.Sprint(l.Folders)+" "+string(l.Theirs))
	}
	if want := []string{`[apps/web/old] 5`}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q\nunread %v unseen %v", got, want, out.Unread, out.Unseen)
	}
}
