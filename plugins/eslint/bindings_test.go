package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestTheBindingsGiveAWholePreset: every eslint entry of the rulebook's bindings, with its options and value (case 25,
// rule ids made up), gives a preset that holds each one, under a flat config that registers each plugin. Risk: a plugin
// the book binds and the registry lacks, or a value the plugin does not write, which refuses the whole preset.
func TestTheBindingsGiveAWholePreset(t *testing.T) {
	request := caseRequest(t, "25-preset")
	var req struct {
		Body struct {
			Entries []struct {
				Key            string
				Options, Value json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(request, &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Body.Entries) != 167 {
		t.Fatalf("case 25 holds %d entries, want the book's 167", len(req.Body.Entries))
	}
	text := presetOf(t, request)
	if why := flatFault(text); why != "" {
		t.Fatal(why)
	}
	for _, e := range req.Body.Entries {
		_, rest, ok := strings.Cut(text, "\n      "+quote(e.Key)+": [")
		if !ok {
			t.Errorf("the preset lacks %s", e.Key)
			continue
		}
		if len(e.Value) > 0 && !slices.Contains(valueRules, e.Key) {
			t.Errorf("%s is bound with a value and is not in valueRules, so a read would not give the value back", e.Key)
		}
		want := e.Options
		if len(want) == 0 {
			want = e.Value
		}
		var written []any
		if err := json.NewDecoder(strings.NewReader("[" + rest)).Decode(&written); err != nil {
			t.Fatalf("%s: %v", e.Key, err)
		}
		if len(want) == 0 {
			if len(written) != 1 {
				t.Errorf("%s is written as %v, want the severity alone", e.Key, written)
			}
			continue
		}
		var option any
		if err := json.Unmarshal(want, &option); err != nil {
			t.Fatal(err)
		}
		if len(written) != 2 || !reflect.DeepEqual(written[1], option) {
			t.Errorf("%s is written as %v, want its option %s", e.Key, written, want)
		}
	}
}

// TestATypedRuleOfAnotherPluginReadsTypes: a rule of a plugin other than typescript-eslint that needs types is written
// on TypeScript files with projectService, under its own plugin's registration.
func TestATypedRuleOfAnotherPluginReadsTypes(t *testing.T) {
	text := presetOf(t, presetRequest(entry("vitest/unbound-method", "error", "")))
	want := "\"files\": [\n      \"" + typedGlob + "\"\n    ],\n" + projectService + "    \"plugins\": {\n      \"vitest\": vitest\n    },\n"
	if !strings.Contains(text, want) {
		t.Fatalf("the typed rule is not on TypeScript files with projectService:\n%s", text)
	}
}
