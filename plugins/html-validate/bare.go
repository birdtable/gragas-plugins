package main

import (
	"encoding/json"
	"reflect"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// bareValues gives a line whose two sides differ in their options alone as the two option objects: html-validate's
// rules take options and no value, so the options are what a project can keep as its own. A line that switches the
// rule off stays as it is, as its severity is not ours, and so does one whose options hold what show added, which
// build does not take.
func bareValues(lines []wire.CompareLine) {
	for i := range lines {
		var ours, theirs map[string]any
		if json.Unmarshal(lines[i].Ours, &ours) != nil || json.Unmarshal(lines[i].Theirs, &theirs) != nil ||
			!reflect.DeepEqual(ours["severity"], theirs["severity"]) {
			continue
		}
		was, isWas := ours["options"].(map[string]any)
		is, isIs := theirs["options"].(map[string]any)
		_, elements := is[shownElements]
		_, aria := is[shownAria]
		if isWas && isIs && !elements && !aria {
			lines[i].Ours, lines[i].Theirs = bare(was), bare(is)
		}
	}
}

func bare(value any) wire.Value {
	// what was decoded from JSON is JSON again
	data, _ := json.Marshal(value)
	return data
}
