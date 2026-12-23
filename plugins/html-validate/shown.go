package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The options of a rule that is on say these two settings of the whole config, which change what rules report.
const (
	shownElements = "configElements"
	shownAria     = "configAria"
)

// configWide reads the printed config's keys beside rules: what is shown in every rule that is on, and a refusal of a
// key that changes a report and cannot be shown. elements that are html5 alone are the tool's own.
func configWide(printed []byte) (map[string]json.RawMessage, error) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(printed, &doc); err != nil {
		return nil, plugin.Unreadablef("/have", "html-validate printed no config: %v", err)
	}
	shown := map[string]json.RawMessage{}
	refuse := func(format string, args ...any) (map[string]json.RawMessage, error) {
		return nil, plugin.Refusedf("/config/0/data", format+": take it out of the config, or out of what it extends, to run the check", args...)
	}
	for _, key := range slices.Sorted(maps.Keys(doc)) {
		value := string(doc[key])
		switch key {
		case "$schema", "extends", "root", "rules":
		case "plugins":
			if value != "[]" && value != "null" {
				return refuse("the config loads plugins, which change what is reported and stand in no entry")
			}
		case "transform":
			if value != "{}" && value != "null" {
				return refuse("the config sets transform, which changes what is read and stands in no entry")
			}
		case "aria":
			shown[shownAria] = doc[key]
		case "elements":
			var list []any
			if err := json.Unmarshal(doc[key], &list); err != nil {
				return refuse("the config's elements are no list")
			}
			for _, one := range list {
				switch element := one.(type) {
				case map[string]any:
				case string:
					if element != "html5" {
						return refuse("the config takes elements from %s, and what that holds cannot be shown", element)
					}
				default:
					return refuse("one of the config's elements is neither a name nor an object")
				}
			}
			if len(list) != 1 || list[0] != "html5" {
				shown[shownElements] = doc[key]
			}
		default:
			return refuse("the config sets %s, which this plugin does not know and stands in no entry", key)
		}
	}
	return shown, nil
}

// show adds what the whole config says to the options of a rule that is on.
func show(e *wire.Entry, shown map[string]json.RawMessage) error {
	if !e.On || len(shown) == 0 {
		return nil
	}
	options := map[string]json.RawMessage{}
	if len(e.Options) > 0 && json.Unmarshal(e.Options, &options) != nil {
		return plugin.Unreadablef("/have", "the options of %s are no object", e.Key)
	}
	maps.Copy(options, shown)
	body, err := json.Marshal(options)
	if err != nil {
		return plugin.Bugf("the options of %s did not encode: %v", e.Key, err)
	}
	e.Options = body
	return nil
}

// ownOptions is an entry's options without what show added, which is the project's own setting and no rule's option,
// and a note where something was taken out.
func ownOptions(e wire.PresetEntry) (wire.Value, string) {
	var options map[string]json.RawMessage
	if json.Unmarshal(e.Options, &options) != nil {
		return e.Options, ""
	}
	n := len(options)
	delete(options, shownElements)
	delete(options, shownAria)
	if len(options) == n {
		return e.Options, ""
	}
	note := fmt.Sprintf("%s: the config's own elements and aria are not written, so add them to the project's config", e.Key)
	if len(options) == 0 {
		return nil, note
	}
	body, err := json.Marshal(options)
	if err != nil {
		return e.Options, ""
	}
	return body, note
}
