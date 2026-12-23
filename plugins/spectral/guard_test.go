package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const unknown = `[{"code":"unrecognized-format","path":[],"message":"The provided document does not match any of the registered formats",` +
	`"severity":1,"range":{"start":{"line":0,"character":0},"end":{"line":0,"character":0}},"source":"/scratch/clean.yaml"}]`

// names is the guard's run: the names its rule reports, and, where unread, the code of a document of no
// format.
func names(rules, functions []string, unread bool) wire.Result {
	names, _ := json.Marshal(map[string][]string{"rules": rules, "functions": functions})
	out := []map[string]any{{"code": guardRule, "message": string(names), "severity": 2, "source": "/scratch/" + guardDocName}}
	if unread {
		out = append(out, map[string]any{"code": unrecognized, "message": "no format", "severity": 1, "source": "/scratch/" + guardDocName})
	}
	b, _ := json.Marshal(out)
	return ran(0, string(b), "")
}

func listed() []string { return slices.Sorted(maps.Keys(oasRules)) }

// asked is the guard's run of the program the rules are listed from.
func asked() wire.Result { return names(listed(), append(slices.Clone(core), "default"), true) }

func findings(t *testing.T, config wire.Config, have ...wire.Result) string {
	t.Helper()
	resp, err := Spectral{}.Findings(wire.FindingsRequest{Gathered: gathered([]wire.Config{config}, have...), Fixtures: []string{"clean.yaml"}})
	if err != nil {
		return err.Error()
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestGuard holds that a run is one only where the program itself names the rules listed and reports a
// document of no format. Risk: a rule listed as on that the installed ruleset does not hold.
func TestGuard(t *testing.T) {
	clean := ran(0, "[]", "")
	for name, c := range map[string]struct {
		have []wire.Result
		want []string
	}{
		"the program listed":     {[]wire.Result{asked(), clean}, []string{`"ran":true`}},
		"a rule less":            {[]wire.Result{names(listed()[1:], core, true), clean}, []string{`"ran":false`, "no rule " + listed()[0]}},
		"a rule more":            {[]wire.Result{names(append(listed(), "oas9-new"), core, true), clean}, []string{`"ran":false`, "the rule oas9-new"}},
		"a function less":        {[]wire.Result{names(listed(), core[1:], true), clean}, []string{`"ran":false`, "no function " + core[0]}},
		"no code for unread":     {[]wire.Result{names(listed(), core, false), clean}, []string{`"ran":false`, "spectral-core reported no unrecognized-format"}},
		"the guard did not load": {[]wire.Result{ran(2, "", "Error running Spectral!"), clean}, []string{`"ran":false`, "Error running Spectral"}},
		"not asked":              {[]wire.Result{clean}, []string{`"ran":false`, "not asked"}},
	} {
		got := findings(t, conf("spectral.yaml", "extends: spectral:oas\n"), c.have...)
		for _, w := range c.want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s does not hold %s", name, got, w)
			}
		}
	}
	_, err := Spectral{}.Entries(wire.EntriesRequest{Gathered: gathered(nil, names(listed()[1:], core, true), clean), Target: "api-spec"})
	if err == nil || !strings.Contains(err.Error(), "no rule "+listed()[0]) {
		t.Errorf("entries: %v, want a refusal naming the rule", err)
	}
	for _, f := range []wire.For{wire.ForConfig, wire.ForRun} {
		resp, err := Spectral{}.Plan(wire.PlanRequest{Gathered: gathered(nil), For: f, Target: "api-spec", Fixtures: []string{"a.yaml"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.Steps) != 2 || resp.Steps[0].Run == nil || !slices.Contains(resp.Steps[0].Run.Argv, "{scratch}/"+guardName) {
			t.Errorf("plan for %v: the guard is not the first of two runs", f)
		}
	}
	_, err = Spectral{}.Plan(wire.PlanRequest{Gathered: gathered(nil), For: wire.ForRun, Target: "api-spec", Fixtures: []string{guardDocName}})
	if err == nil {
		t.Error("plan: a fixture at the guard's own path was taken")
	}
}

// TestUnreadDocument holds that a document of a format Spectral does not know is no clean run: never under the
// preset, and under a project's own ruleset only where a rule that names no format is on. Risk: a document no
// rule judged, passed.
func TestUnreadDocument(t *testing.T) {
	const preset = "# generated\n{\"extends\": [[\"spectral:oas\", \"off\"]], \"rules\": {\"mine\": {\"given\": \"$\", \"then\": {\"function\": \"truthy\"}}}}\n"
	have := []wire.Result{asked(), ran(0, unknown, "")}
	for name, c := range map[string]struct {
		text string
		ran  bool
	}{
		"the preset":                   {preset, false},
		"the ruleset of the tool":      {"extends: spectral:oas\n", false},
		"a rule of a format":           {"rules:\n  mine: {given: $, formats: [oas3], then: {function: truthy}}\n", false},
		"a rule of no format, off":     {"rules:\n  mine: {given: $, recommended: false, then: {function: truthy}}\n", false},
		"a rule that reads any format": {"rules:\n  mine: {given: $, then: {function: truthy}}\n", true},
		"such a rule beside the oas's": {"extends: spectral:oas\nrules:\n  mine: {given: $, then: {function: truthy}}\n", true},
	} {
		got := findings(t, conf("spectral.yaml", c.text), have...)
		if want := fmt.Sprintf(`"ran":%v`, c.ran); !strings.Contains(got, want) || (!c.ran && !strings.Contains(got, "clean.yaml")) {
			t.Errorf("%s: %s, want %s naming the file", name, got, want)
		}
	}
}

// TestRefusedRulesets holds the refusals of a ruleset that would leave a rule reading otherwise than its entry
// says.
func TestRefusedRulesets(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"a name of the oas rules": {"rules:\n  info-contact: {given: $.info, then: {function: truthy}}\n", "info-contact"},
		"an empty formats":        {"rules:\n  mine: {given: $, formats: [], then: {function: truthy}}\n", "formats"},
	} {
		if _, err := parse(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want a refusal naming %s", name, err, c.want)
		}
	}
	on := wire.PresetEntry{Key: "info-contact", Severity: wire.SeverityError}
	_, err := Spectral{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{on, on}})
	if err == nil || !strings.Contains(err.Error(), "two entries") {
		t.Errorf("preset: %v, want a refusal of the second entry", err)
	}
}
