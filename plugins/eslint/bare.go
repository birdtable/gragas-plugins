package main

import (
	"encoding/json"
	"reflect"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// bareValues gives a line whose two sides differ in their value alone as the two values: that is how the rule book
// writes an entry, and what a project can keep as its own. A line that switches the rule off stays as it is, as its
// severity is not ours.
func bareValues(lines []wire.CompareLine) {
	for i := range lines {
		ours, theirs := members(lines[i].Ours), members(lines[i].Theirs)
		if ours["value"] == nil || theirs["value"] == nil || !reflect.DeepEqual(ours["severity"], theirs["severity"]) ||
			!reflect.DeepEqual(ours["options"], theirs["options"]) || saysMore(ours) || saysMore(theirs) {
			continue
		}
		lines[i].Ours, lines[i].Theirs = alone(ours["value"]), alone(theirs["value"])
	}
}

// members is a side of a line by its members, none where it is no object.
func members(side wire.Value) map[string]any {
	var out map[string]any
	if json.Unmarshal(side, &out) != nil {
		return nil
	}
	return out
}

// saysMore is whether a side says more than an entry does, such as the files of an override.
func saysMore(side map[string]any) bool {
	for member := range side {
		if member != "severity" && member != "value" && member != "options" {
			return true
		}
	}
	return false
}

func alone(value any) wire.Value {
	// what was decoded from JSON is JSON again
	data, _ := json.Marshal(value)
	return data
}
