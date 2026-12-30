package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func preset(key, options, rule string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}}
	if options != "" {
		e.Options = wire.Value(options)
	}
	return e
}

// TestCompare: each entry has an answer against what html-validate printed of the project's config, and so does each
// rule only the project sets. Risk: a project's weaker line reads as covered, or a line has no answer.
func TestCompare(t *testing.T) {
	print := `{"rules":{"no-inline-style":"error","void-style":"warn","deprecated":["off"],"attr-case":["error",{"style":"upper"}],"no-dup-id":2}}`
	out, err := HTMLValidate{}.Compare(wire.CompareRequest{
		ToolVersion: "11.29.0",
		Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{
			preset("no-inline-style", "", "covered"),
			preset("void-style", "", "warns"),
			preset("deprecated", "", "off-there"),
			preset("attr-case", `{"style":"lower"}`, "no-direction"),
		}}},
		Own:     []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Results: []wire.Result{ran(0, print, "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict))
		if l.Line != 0 || l.File != ".htmlvalidate.json" {
			t.Errorf("%s: names %s:%d", l.Rule, l.File, l.Line)
		}
	}
	for _, m := range out.Missing {
		got = append(got, m.Rule+" missing")
	}
	for _, u := range out.Unread {
		got = append(got, "unread "+u.Why)
	}
	for _, u := range out.Unseen {
		got = append(got, "unseen "+u.Why)
	}
	want := []string{"covered covered", "warns weaker", "no-direction weaker", " extra", "off-there missing"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// TestCompareSaysWhatItCouldNotRead: with no print, and with a second config, that file is unseen.
func TestCompareSaysWhatItCouldNotRead(t *testing.T) {
	own := func(name string) wire.File { return wire.File{Path: name, Data: wire.Bytes{Data: []byte(rc)}} }
	out, err := HTMLValidate{}.Compare(wire.CompareRequest{ToolVersion: "11.29.0", Own: []wire.File{own(".htmlvalidate.json"), own(".htmlvalidate.js")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Unread) != 1 || len(out.Unseen) != 1 || len(out.Lines) != 0 || len(out.Missing) != 0 {
		t.Errorf("got %+v", out)
	}
}

// TestCompareSaysAKnownDifferenceAsALine: a setting that differs is a line, and no rule reads covered beside what was
// not seen whole. Risk: a difference ends as unread, or a weaker config reads as covered.
func TestCompareSaysAKnownDifferenceAsALine(t *testing.T) {
	tests := preset("void-style", "", "tests")
	tests.Files = []string{"test/**"}
	for _, c := range []struct {
		name    string
		entries []wire.BuildEntry
		want    []string
		unread  int
	}{
		{"no direction", []wire.BuildEntry{preset("attr-case", `{"style":"lower"}`, "case")}, []string{"case weaker ?"}, 0},
		{"beside what one file does not show", []wire.BuildEntry{preset("no-inline-style", "", "covered"), preset("attr-case", `{"style":"lower"}`, "case"), tests}, []string{"covered covered ?", "case weaker ?"}, 0},
	} {
		out, err := HTMLValidate{}.Compare(wire.CompareRequest{
			ToolVersion: "11.29.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: c.entries}},
			Own:         []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
			Results:     []wire.Result{ran(0, `{"rules":{"no-inline-style":"error","attr-case":["error",{"style":"upper"}]}}`, "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			if l.Verdict == wire.VerdictExtra {
				continue
			}
			looser := "true"
			if l.Looser == nil {
				looser = "?"
			}
			got = append(got, l.Rule+" "+string(l.Verdict)+" "+looser)
		}
		if !slices.Equal(got, c.want) || len(out.Unread)+len(out.Unseen) != c.unread {
			t.Errorf("%s: lines %q, unread %+v, unseen %+v", c.name, got, out.Unread, out.Unseen)
		}
	}
}

// TestCompareOfARuleForSomeFiles: a rule the config holds nowhere is missing; one the probe shows off is weaker where
// the probe is one of its files, and unseen where it is not.
func TestCompareOfARuleForSomeFiles(t *testing.T) {
	for _, c := range []struct {
		name, files, print     string
		lines, missing, unseen int
	}{
		{"nowhere", "test/**", `{"rules":{}}`, 0, 1, 0},
		{"off where the probe is", "**/*.html", `{"rules":{"void-style":"off"}}`, 1, 0, 0},
		{"off outside its files", "test/**", `{"rules":{"void-style":"off"}}`, 0, 0, 1},
	} {
		entry := preset("void-style", "", "tests")
		entry.Files = []string{c.files}
		out, unseen, err := HTMLValidate{}.compared(wire.CompareRequest{
			ToolVersion: "11.29.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry}}},
			Own:         []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
			Results:     []wire.Result{ran(0, c.print, "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Lines) != c.lines || len(out.Missing) != c.missing || len(unseen) != c.unseen {
			t.Errorf("%s: lines %+v, missing %+v, unseen %+v", c.name, out.Lines, out.Missing, unseen)
		}
	}
}

// TestCompareFollowsAClosedListOfKeys: a key or value that is not listed is said.
func TestCompareFollowsAClosedListOfKeys(t *testing.T) {
	for name, texts := range map[string][]string{
		".htmlvalidate.json": {`{"extends":["html-validate-pkg"]}`, `{"elements":["./mine.js"]}`, `{"elements":[]}`,
			`{"extends":["./vendor/.gragas/presets/html-validate/x.mjs"]}`, `{"extends":"../other/.gragas/presets/html-validate/x.mjs"}`,
			`{"elements":["pkg/.gragas/presets/html-validate/x.json"]}`, `{"transform":{".*":"./mine.js"}}`, `{"other":1}`},
		".htmlvalidate.js": {`module.exports = { ...base };`, `module.exports = make();`, `module.exports = { rules };`},
	} {
		for _, text := range texts {
			if keys, _ := notFollowed(name, text); len(keys) == 0 {
				t.Errorf("not said: %s", text)
			}
		}
	}
	for name, text := range map[string]string{
		".htmlvalidate.json": `{"root":true,"extends":["html-validate:recommended","./.gragas/presets/html-validate/x.mjs"],"elements":["html5"],"transform":{"^.*\\.vue$":"html-validate-vue"}}`,
		".htmlvalidate.mjs":  "// built\nexport default {\"rules\": {\"deprecated\": \"error\"}};\n",
	} {
		if keys, own := notFollowed(name, text); len(keys) != 0 || own {
			t.Errorf("%s: %v %v", text, keys, own)
		}
	}
}

// TestCompareFindsThePlacedFileFromTheConfigsFolder: a config below the project's folder climbs to it.
func TestCompareFindsThePlacedFileFromTheConfigsFolder(t *testing.T) {
	text := `{"extends":["../.gragas/presets/html-validate/x.mjs"]}`
	if keys, _ := notFollowed("web/.htmlvalidate.json", text); len(keys) != 0 {
		t.Errorf("%v", keys)
	}
}

// TestCompareOfAConfigThatIsNotAlone: where html-validate takes more than the one file printed, the answer says so,
// calls nothing covered and calls no rule missing that the file does not state. Risk: a parent's line, a second rc file
// or a flat config changes what is checked, and the rule reads covered or missing.
func TestCompareOfAConfigThatIsNotAlone(t *testing.T) {
	for _, c := range []struct {
		name  string
		own   []string
		text  string
		why   string
		lines []string
	}{
		{"below the root", []string{"web/.htmlvalidate.json"}, `{}`, "root", nil},
		{"below the root, root true", []string{"web/.htmlvalidate.json"}, `{"root":true}`, "root", nil},
		{"alone at the root", []string{".htmlvalidate.json"}, `{}`, "", []string{"covered covered", "warns weaker", "off missing", "unstated missing"}},
		{"two rc files", []string{".htmlvalidate.json", ".htmlvalidate.js"}, `{"root":true}`, ".htmlvalidate.js", []string{"warns weaker", "off missing"}},
		{"a flat config beside an rc file", []string{".htmlvalidate.json", "html-validate.config.mjs"}, `{}`, "flat", nil},
		{"a flat config first", []string{"html-validate.config.mjs", ".htmlvalidate.json"}, `{}`, "flat", nil},
		{"a flat config alone", []string{"html-validate.config.ts"}, `{}`, "flat", nil},
	} {
		var own []wire.File
		for _, path := range c.own {
			own = append(own, wire.File{Path: path, Data: wire.Bytes{Data: []byte(c.text)}})
		}
		out, err := HTMLValidate{}.Compare(wire.CompareRequest{
			ToolVersion: "11.29.0",
			Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{
				preset("no-inline-style", "", "covered"), preset("void-style", "", "warns"),
				preset("deprecated", "", "off"), preset("attr-case", "", "unstated"),
			}}},
			Own:     own,
			Results: []wire.Result{ran(0, `{"rules":{"no-inline-style":"error","void-style":"warn","deprecated":"off"}}`, "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			got = append(got, l.Rule+" "+string(l.Verdict))
		}
		for _, m := range out.Missing {
			got = append(got, m.Rule+" missing")
		}
		if !slices.Equal(got, c.lines) || len(out.Unread) != 0 {
			t.Errorf("%s: got %q, unread %+v; want %q", c.name, got, out.Unread, c.lines)
		}
		var why []string
		for _, u := range out.Unseen {
			why = append(why, u.Why)
		}
		if c.why == "" && len(why) != 0 || c.why != "" && (len(why) != 1 || !strings.Contains(why[0], c.why)) {
			t.Errorf("%s: unseen %q, want one naming %q", c.name, why, c.why)
		}
	}
}

// TestCompareGivesTheirsOnARuleThatIsOff: a weaker line says the project's whole value, so that it can be recorded and
// a later, looser one told from it.
func TestCompareGivesTheirsOnARuleThatIsOff(t *testing.T) {
	tests := preset("void-style", "", "tests")
	tests.Files = []string{"**/*.html"}
	for print, want := range map[string]string{
		`{"rules":{"void-style":"off"}}`:                    `{"severity":"off"}`,
		`{"rules":{"void-style":["off",{"style":"omit"}]}}`: `{"options":{"style":"omit"},"severity":"off"}`,
	} {
		out, err := HTMLValidate{}.Compare(wire.CompareRequest{
			ToolVersion: "11.29.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{tests}}},
			Own:         []wire.File{{Path: ".htmlvalidate.json", Data: wire.Bytes{Data: []byte(`{}`)}}},
			Results:     []wire.Result{ran(0, print, "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker || string(out.Lines[0].Theirs) != want {
			t.Errorf("%s: lines %+v, want theirs %s", print, out.Lines, want)
		}
	}
}
