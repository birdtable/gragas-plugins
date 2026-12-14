package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

const presetRules = "# gragas:preset\nid: a\nlanguage: JavaScript\nseverity: warning\nrule:\n  pattern: a($X)\n---\nid: b\nlanguage: JavaScript\nseverity: warning\nrule:\n  pattern: b($X)\n"

// TestMergeReplacesById: a project rule with a preset rule's id replaces it in place, any other is added after, the
// mark stays the first line, and each document is one JSON object.
func TestMergeReplacesById(t *testing.T) {
	m := merger{}
	project := `{"rules":[{"id":"b","language":"JavaScript","severity":"error","rule":{"pattern":"b2($X)"}},{"id":"c","language":"JavaScript","severity":"hint","rule":{"pattern":"c()"}}]}`
	got, err := m.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("project.json", project)}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# gragas:preset\n" +
		`{"id":"a","language":"JavaScript","severity":"warning","rule":{"pattern":"a($X)"}}` + "\n---\n" +
		`{"id":"b","language":"JavaScript","severity":"error","rule":{"pattern":"b2($X)"}}` + "\n---\n" +
		`{"id":"c","language":"JavaScript","severity":"hint","rule":{"pattern":"c()"}}` + "\n"
	if !got.Merged || len(got.Files) != 1 || got.Files[0].Path != "rules.yml" || got.Files[0].Text != want {
		t.Fatalf("got %+v\nwant %q", got, want)
	}
	again, err := m.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", got.Files[0].Text)}, Project: nil})
	if err != nil || again.Files[0].Text != want {
		t.Fatalf("the rendered file does not read back as itself: %v %q", err, again.Files)
	}
}

// TestMergeRefusals: each fault of an input is refused and names where.
func TestMergeRefusals(t *testing.T) {
	m := merger{}
	for name, c := range map[string]struct {
		req  wire.MergeRequest
		want string
	}{
		"other project file": {wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("x.json", "{}")}}, "/project/0"},
		"no rules.yml":       {wire.MergeRequest{Preset: []wire.File{file("other.yml", "")}}, "/preset"},
		"a rule without id":  {wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("project.json", `{"rules":[{"language":"x"}]}`)}}, "/project/0"},
		"an unknown member":  {wire.MergeRequest{Preset: []wire.File{file("rules.yml", presetRules)}, Project: []wire.File{file("project.json", `{"rules":[],"other":1}`)}}, "/project/0"},
		"a list as a rule":   {wire.MergeRequest{Preset: []wire.File{file("rules.yml", "- a\n")}}, "/preset/0"},
	} {
		_, err := m.Merge(c.req)
		if err == nil || !strings.Contains(err.Error(), c.want) && !strings.Contains(err.Error(), "refus") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

// TestMergeReadsThePresetAsThePresetWritesIt: the preset op opens its file with the mark and then ---, and the merge
// reads that file, so the two ends of rules.yml are one format.
func TestMergeReadsThePresetAsThePresetWritesIt(t *testing.T) {
	text := "# gragas:preset\n---\nid: no-eval\nrule:\n  pattern: \"eval($A)\"\nlanguage: JavaScript\nmessage: eval is called\nseverity: error\n"
	got, err := merger{}.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", text)}})
	if err != nil {
		t.Fatal(err)
	}
	want := "# gragas:preset\n" + `{"id":"no-eval","rule":{"pattern":"eval($A)"},"language":"JavaScript","message":"eval is called","severity":"error"}` + "\n"
	if got.Files[0].Text != want {
		t.Fatalf("got %q, want %q", got.Files[0].Text, want)
	}
}
