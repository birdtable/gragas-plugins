package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestTheBindingsGiveAWholePreset: every eslint entry of the rulebook's bindings, with its options and value (testdata/bindings,
// rule ids made up), gives a preset that holds each one, under a flat config that registers each plugin. Risk: a plugin
// the book binds and the registry lacks, or a value the plugin does not write, which refuses the whole preset.
func TestTheBindingsGiveAWholePreset(t *testing.T) {
	// Not a case of testdata/cases: gragas reads each preset case back from the first recorded run of its tool
	// version, which holds two entries.
	request := bindingsFile(t, "request.json")
	var req struct {
		Body struct {
			Packages []struct {
				Entries []struct {
					Key            string
					Options, Value json.RawMessage
				}
			}
		}
	}
	if err := json.Unmarshal(request, &req); err != nil {
		t.Fatal(err)
	}
	if len(req.Body.Packages[0].Entries) != 167 {
		t.Fatalf("the request holds %d entries, want the book's 167", len(req.Body.Packages[0].Entries))
	}
	var got, golden any
	if err := json.Unmarshal(answer(t, request), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(bindingsFile(t, "response.json"), &golden); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, golden) {
		t.Error("the preset is not testdata/bindings/response.json")
	}
	text := presetOf(t, request)
	if why := flatFault(text); why != "" {
		t.Fatal(why)
	}
	for _, e := range req.Body.Packages[0].Entries {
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

func bindingsFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "bindings", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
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

// TestESLintReactsTypedRulesReadTypes holds the five rules @eslint-react 5.28.8 marks as using the type checker to the
// typed object: without projectService each of them stops the run.
func TestESLintReactsTypedRulesReadTypes(t *testing.T) {
	for _, name := range []string{"no-implicit-children", "no-implicit-key", "no-implicit-ref", "no-leaked-conditional-rendering", "no-unused-props"} {
		text := presetOf(t, presetRequest(entry("@eslint-react/"+name, "error", "")))
		if !strings.Contains(text, "\"files\": [\n      \""+typedGlob+"\"\n    ],\n"+projectService) {
			t.Errorf("%s is not on TypeScript files with projectService:\n%s", name, text)
		}
	}
}
