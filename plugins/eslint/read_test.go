package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// readEntries is the entries of a case's request, each key to "off" or its severity.
func readEntries(t *testing.T, name string) map[string]string {
	t.Helper()
	var resp struct {
		Ok struct {
			Entries []struct {
				Key, Severity string
				On            bool
			}
		}
	}
	out := answer(t, caseRequest(t, name))
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Ok.Entries {
		if _, twice := got[e.Key]; twice {
			t.Fatalf("%s is read twice: %s", e.Key, out)
		}
		got[e.Key] = e.Severity
		if !e.On {
			got[e.Key] = "off"
		}
	}
	return got
}

// TestTheConfigReadFindsTheTypedRules: the preset of a typed rule, a core rule and the setting, read back from the
// tool's own prints for a JavaScript and a TypeScript file, gives each entry on at the severity written, and a plain rule the config holds for JavaScript files alone.
func TestTheConfigReadFindsTheTypedRules(t *testing.T) {
	got := readEntries(t, "23-entries")
	for _, key := range []string{scopeMark + "typescript-eslint/no-floating-promises", directivesKey, "no-var", "no-debugger"} {
		if got[key] != "error" {
			t.Errorf("%s reads as %q, want error: %v", key, got[key], got)
		}
	}
}

// TestAConfigWithNoTypeScriptPatternReads: ESLint prints "undefined" for a TypeScript file no config object names.
func TestAConfigWithNoTypeScriptPatternReads(t *testing.T) {
	if got := readEntries(t, "24-entries"); got["no-var"] != "error" {
		t.Errorf("no-var reads as %q, want error: %v", got["no-var"], got)
	}
}

// TestARuleLowerForOneFileIsNotHidden: of a rule both prints hold, the read gives the weaker; a typed rule, or one of TypeScript alone, is read from
// the TypeScript print alone, since a config turns it off for JavaScript files.
func TestARuleLowerForOneFileIsNotHidden(t *testing.T) {
	typed := scopeMark + "typescript-eslint/no-floating-promises"
	alone := scopeMark + "typescript-eslint/no-require-imports"
	printed := func(rules string) string {
		b, err := json.Marshal(`{"rules":{` + rules + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		return `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
	}
	js := printed(`"a":[2],"b":[0],"only-js":[2],"` + typed + `":[0],"` + alone + `":[0]`)
	ts := printed(`"a":[1],"b":[2],"only-ts":[2],"` + typed + `":[2],"` + alone + `":[2]`)
	out := answer(t, []byte(`{"body":{"config":[],"have":[`+js+`,`+ts+`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":3,"features":[],"op":"entries"}`))
	var resp struct {
		Ok struct {
			Entries []struct {
				Key, Severity string
				On            bool
			}
		}
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Ok.Entries {
		got[e.Key] = e.Severity
		if !e.On {
			got[e.Key] = "off"
		}
	}
	for key, want := range map[string]string{"a": "warning", "b": "off", "only-js": "error", "only-ts": "error", typed: "error", alone: "error"} {
		if got[key] != want {
			t.Errorf("%s reads as %q, want %q: %s", key, got[key], want, out)
		}
	}
}

// TestTheConfigReadPrintsATypeScriptFileToo: the config read prints the config of a JavaScript file and of a TypeScript
// one, since ESLint prints only what applies to the file named.
func TestTheConfigReadPrintsATypeScriptFileToo(t *testing.T) {
	out := string(answer(t, caseRequest(t, "1-plan")))
	for _, probe := range []string{"{scratch}/probe.js", "{scratch}/probe.ts"} {
		if !strings.Contains(out, probe) {
			t.Errorf("no step prints the config of %s: %s", probe, out)
		}
	}
}
