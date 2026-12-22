package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// directivesKey is the one setting an entry may name: it is a member of a config object's linterOptions, not a rule.
const directivesKey = "linterOptions.reportUnusedDisableDirectives"

// noRule is the names of a config object's members and of their settings: none is a rule of ESLint, so a key that is
// one of them has no place in the preset.
var noRule = []string{
	"allowDefaultProject", "ecmaVersion", "files", "globals", "ignores", "language", "languageOptions", "linterOptions",
	"name", "noInlineConfig", "parser", "parserOptions", "plugins", "processor", "projectService",
	"reportUnusedDisableDirectives", "reportUnusedInlineConfigs", "rules", "settings", "sourceType",
}

// refuseNoPlace refuses, by name, an entry the preset has no place for: a key with a dot that is not the setting, the
// name of a config object's member, options on the setting, which takes a severity alone, and a value that would be
// lost: adapter.yaml places value and severity both at /0, so only the severity's own number may stand in value.
func refuseNoPlace(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if v := string(e.Value); v != "" && v != "null" && v != severityNumber(e) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/value", i), "the value %s of %s is not written by this plugin: it takes options that are an object, and no list or plain value", v, e.Key)
		}
		if v := string(e.Value); v != "" && v != "null" && slices.Contains(numberRules, e.Key) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/value", i), "the value %s of %s cannot be told from its severity, since the rule takes a number: write the number in options, as {\"max\": 4}, and no value", v, e.Key)
		}
		switch {
		case e.Key == directivesKey:
			if len(e.Options) > 0 {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s takes a severity and no options", e.Key)
			}
		case strings.Contains(e.Key, ".") || slices.Contains(noRule, e.Key):
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%q is not a rule, and the only setting this plugin writes is %s", e.Key, directivesKey)
		}
	}
	return nil
}

// severityNumber is the number ESLint prints for the entry's severity, which a read of a config reports as its value.
func severityNumber(e wire.PresetEntry) string {
	switch {
	case e.Off:
		return "0"
	case e.Severity == wire.SeverityWarning:
		return "1"
	default:
		return "2"
	}
}

// directivesObject is the config object that holds the setting, from what the declarative writer made of its entry:
// an array of the severity alone.
func directivesObject(written json.RawMessage) (string, error) {
	var value []json.RawMessage
	if err := json.Unmarshal(written, &value); err != nil || len(value) != 1 {
		return "", plugin.Bugf("preset: %s was not written as a severity alone: %s", directivesKey, written)
	}
	return "  {\n    \"files\": [\n      " + quote(flatFiles) + "\n    ],\n" +
		"    \"linterOptions\": {\n      \"reportUnusedDisableDirectives\": " + string(value[0]) + "\n    }\n  }", nil
}

// withDirectives adds the setting to the entries of a printed config, which holds it under linterOptions as 0, 1 or 2,
// the scale of a rule's severity. A config printed without it is left as it is.
func withDirectives(resp wire.EntriesResponse, have []wire.Result) (wire.EntriesResponse, error) {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind != wire.KindRun || have[i].Stdout == nil {
			continue
		}
		var printed struct {
			LinterOptions struct {
				ReportUnusedDisableDirectives *int `json:"reportUnusedDisableDirectives"`
			} `json:"linterOptions"`
		}
		where := fmt.Sprintf("/have/%d/stdout", i)
		if err := json.Unmarshal(have[i].Stdout.Data, &printed); err != nil {
			return resp, plugin.Unreadablef(where, "the printed config's linterOptions do not read: %v", err)
		}
		n := printed.LinterOptions.ReportUnusedDisableDirectives
		if n == nil {
			return resp, nil
		}
		e := wire.Entry{Key: directivesKey, On: *n != 0, Value: wire.Value(strconv.Itoa(*n))}
		switch *n {
		case 0:
		case 1:
			e.Severity = wire.SeverityWarning
		case 2:
			e.Severity = wire.SeverityError
		default:
			return resp, plugin.Unreadablef(where, "%s is %d, which is no severity", directivesKey, *n)
		}
		resp.Entries = append(resp.Entries, e)
		slices.SortFunc(resp.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
		return resp, nil
	}
	return resp, nil
}
