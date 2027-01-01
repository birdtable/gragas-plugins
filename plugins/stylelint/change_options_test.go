package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangeTakesTheOptionsPlaceWhereThereIsNoValue: an object is the entry's options there, as gragas puts it. A
// number or a string cannot be, since Stylelint's secondary options are an object, and is said as not done.
func TestAChangeTakesTheOptionsPlaceWhereThereIsNoValue(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change, want string
		notDone      int
	}{
		"an object": {`{"ignoreUnits":["em"]}`, `"number-max-precision":[true,{"ignoreUnits":["em"],"severity":"error"}]`, 0},
		"a number":  {"3", `"number-max-precision":[true,{"ignoreUnits":["px"],"severity":"error"}]`, 1},
	} {
		entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{
			Key: "number-max-precision", Target: "source", Severity: wire.SeverityError, Rules: []string{"r"},
			Options: wire.Value(`{"ignoreUnits":["px"]}`),
		}}
		got, err := Stylelint{}.Build(wire.BuildRequest{
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
			Changed:  []wire.RuleChange{{Rule: "r", Key: entry.Key, Target: "source", Value: wire.Value(c.change)}},
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var text string
		for _, f := range got.Files {
			text += f.Text
		}
		if said := strings.NewReplacer(" ", "", "\n", "").Replace(text); !strings.Contains(said, c.want) {
			t.Errorf("%s: %s, want %s", name, said, c.want)
		}
		if len(got.NotDone) != c.notDone || c.notDone > 0 && (got.NotDone[0].Rule != "r" || got.NotDone[0].What != whatChange) {
			t.Errorf("%s: not done %+v", name, got.NotDone)
		}
	}
}
