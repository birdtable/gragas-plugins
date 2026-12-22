package main

import (
	"encoding/json"
	"strings"
	"testing"
)

const typedOn = `"parserOptions": {
        "projectService": true`

// TestProjectServiceOnlyForRulesThatNeedTypes: a typed rule, or a typescript-eslint rule the data file does not know,
// turns projectService on and stands on TypeScript files alone; a rule that needs no types does neither.
func TestProjectServiceOnlyForRulesThatNeedTypes(t *testing.T) {
	for _, key := range []string{"@typescript-eslint/no-floating-promises", "@typescript-eslint/a-rule-of-tomorrow"} {
		text := presetOf(t, presetRequest(entry(key, "error", ""), entry("no-var", "error", "")))
		if !strings.Contains(text, typedOn) {
			t.Fatalf("%s: no projectService:\n%s", key, text)
		}
		for _, obj := range strings.Split(text, "\n  },") {
			if strings.Contains(obj, `"`+key+`"`) && strings.Contains(obj, flatFiles) {
				t.Fatalf("%s stands on JavaScript files too, where ESLint has no types for it:\n%s", key, text)
			}
		}
	}
	text := presetOf(t, presetRequest(entry("@typescript-eslint/no-array-constructor", "error", "")))
	if strings.Contains(text, "projectService") {
		t.Fatalf("a rule that needs no types turns projectService on:\n%s", text)
	}
}

// TestARuleThatTakesANumberRefusesABareValue: there the severity's number cannot be told from the rule's own.
func TestARuleThatTakesANumberRefusesABareValue(t *testing.T) {
	out := string(answer(t, presetRequest(entry("max-params", "error", `,"value":2`))))
	if !strings.Contains(out, `"code":"refused"`) || !strings.Contains(out, "max-params") || !strings.Contains(out, `"path":"/entries/0/value"`) {
		t.Fatalf("max-params with value 2 at error: %s, want it refused by name", out)
	}
}

// TestTheRunPlacesATsconfigWhereThereIsNone: a run whose config turns projectService on gets a tsconfig.json, unless
// the config set holds one; a run without types and a config read get none.
func TestTheRunPlacesATsconfigWhereThereIsNone(t *testing.T) {
	preset := `{"data":{"text":"export default [{ languageOptions: { parserOptions: { projectService: true } } }];\n"},"path":"eslint.config.js"}`
	plain := `{"data":{"text":"export default [];\n"},"path":"eslint.config.js"}`
	own := preset + `,{"data":{"text":"{}"},"path":"tsconfig.json"}`
	for name, c := range map[string]struct {
		config, kind string
		placed       bool
	}{"typed": {preset, "run", true}, "with its own": {own, "run", false}, "no types": {plain, "run", false}, "a config read": {preset, "config", false}} {
		req := `{"body":{"config":[` + c.config + `],"fixtures":["a.ts"],"for":"` + c.kind + `","have":[],"round":0,"target":"source","tool_version":"10.16.0"},"contract":3,"features":[],"op":"plan"}`
		var resp struct {
			Ok struct {
				Steps []struct{ Place []struct{ Path string } }
			}
		}
		out := answer(t, []byte(req))
		if err := json.Unmarshal(out, &resp); err != nil || len(resp.Ok.Steps) != 1 {
			t.Fatalf("%s: not one step: %s", name, out)
		}
		placed := false
		for _, f := range resp.Ok.Steps[0].Place {
			placed = placed || f.Path == "tsconfig.json"
		}
		if placed != c.placed {
			t.Errorf("%s: a tsconfig placed: %v, want %v: %s", name, placed, c.placed, out)
		}
	}
}
