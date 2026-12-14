package main

import (
	"errors"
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
		if got := refusedAt(err); got != c.want {
			t.Errorf("%s: refused at %q, want %q (err %v)", name, got, c.want, err)
		}
	}
}

// refusedAt is the pointer of a refusal, and "" for an error that is not one.
func refusedAt(err error) string {
	var e *wire.Error
	if !errors.As(err, &e) || e.Code != wire.CodeRefused {
		return ""
	}
	return e.Path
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

// TestPlanRefusesWhatItDoesNotWrite: a config file that is not rules.yml, or a rules.yml that is not one rule to a document,
// is refused at its pointer, and the rules.yml the merge renders is not.
func TestPlanRefusesWhatItDoesNotWrite(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	plan := func(path, text string) error {
		_, err := p.Plan(wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{{Path: path, Data: &wire.Bytes{Data: []byte(text)}}}},
			For:      "config", Target: "source",
		})
		return err
	}
	if got := refusedAt(plan("sgconfig.yml", "ruleDirs: [rules]\n")); got != "/config/0/path" {
		t.Errorf("a config file that is not rules.yml: refused at %q, want /config/0/path", got)
	}
	if got := refusedAt(plan("rules.yml", "- a\n- b\n")); got != "/config/0/data/text" {
		t.Errorf("a rules.yml that is a list: refused at %q, want /config/0/data/text", got)
	}
	// An anchor and an alias is YAML the SDK's plan reads and this plugin's rendering refuses, so only this plugin's own
	// check can refuse it, at its own pointer.
	if got := refusedAt(plan("rules.yml", "id: a\nrule: &r {pattern: a}\nnot: *r\n")); got != "/config/0/data/text" {
		t.Errorf("a rules.yml with an alias: refused at %q, want /config/0/data/text", got)
	}
	if err := plan("rules.yml", "# gragas:preset\n{\"id\":\"a\",\"language\":\"JavaScript\",\"rule\":{\"pattern\":\"a\"}}\n"); err != nil {
		t.Errorf("a rendered rules.yml was refused: %v", err)
	}
}
