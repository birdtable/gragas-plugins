package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestChanged: a preset rule is held to the last rule of its id in the merge, whether or not its own bytes stand
// somewhere in it, and a rule written otherwise with one value is not a change.
func TestChanged(t *testing.T) {
	const (
		a     = `{"id":"a","severity":"error","n":1}`
		other = `{"id":"a","severity":"off","n":1}`
		moved = `{"n":1,"severity":"error","id":"a"}`
		none  = `{"severity":"error"}`
	)
	for name, c := range map[string]struct {
		preset, merged []string
		want           []string
	}{
		"as it was":                   {[]string{a}, []string{a}, nil},
		"members in another order":    {[]string{a}, []string{moved}, nil},
		"changed":                     {[]string{a}, []string{other}, []string{"rule a"}},
		"gone":                        {[]string{a}, nil, []string{"rule a"}},
		"its id again, otherwise":     {[]string{a}, []string{a, other}, []string{"rule a"}},
		"its id again, then as it":    {[]string{a}, []string{other, a}, nil},
		"an id in capitals is no id":  {[]string{a}, []string{a, `{"ID":"a","severity":"off"}`}, nil},
		"a number written otherwise":  {[]string{a}, []string{`{"id":"a","severity":"error","n":1.0}`}, []string{"rule a"}},
		"no id, as it was":            {[]string{none}, []string{none}, nil},
		"no id, and another after it": {[]string{none}, []string{none, `{"severity":"off"}`}, []string{"rule "}},
	} {
		t.Run(name, func(t *testing.T) {
			merged := make([]json.RawMessage, len(c.merged))
			for i, m := range c.merged {
				merged[i] = json.RawMessage(m)
			}
			preset := []byte(`{"rules":[`)
			for _, p := range c.preset {
				preset = append(preset, p...)
			}
			got, err := changed(append(preset, "]}"...), merged)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

// TestMergeRefusesAPresetIDWrittenAgain: a project's rule under a preset rule's id is refused when it changes the rule,
// also when an equal copy of the preset's rule stands before it.
func TestMergeRefusesAPresetIDWrittenAgain(t *testing.T) {
	const (
		same  = `{"id":"a","language":"JavaScript","severity":"warning","rule":{"pattern":"a($X)"}}`
		other = `{"id":"a","language":"JavaScript","severity":"off","rule":{"pattern":"a($X)"}}`
	)
	for name, project := range map[string]string{
		"once, otherwise":         `{"rules":[` + other + `]}`,
		"twice, the first as it":  `{"rules":[` + same + "," + other + `]}`,
		"twice, the second as it": `{"rules":[` + other + "," + same + `]}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := merger{}.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", mark+same+"\n")}, Project: []wire.File{file("rules.yml", project)}})
			if refusedAt(err) != "/project/0" {
				t.Errorf("got %v, want a refusal at /project/0", err)
			}
		})
	}
}
