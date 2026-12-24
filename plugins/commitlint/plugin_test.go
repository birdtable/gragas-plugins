package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestARuleIsReadByItsLevel(t *testing.T) {
	t.Parallel()
	rules, err := resolved([]byte(`{"rules":{"a":[0],"b":[1,"never"],"c":[2,"always",72]}}`))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		on       bool
		severity wire.Severity
	}{"a": {false, ""}, "b": {true, wire.SeverityWarning}, "c": {true, wire.SeverityError}} {
		e, err := entryOf(name, rules[name])
		if err != nil || e.On != want.on || e.Severity != want.severity {
			t.Errorf("%s: %+v, %v", name, e, err)
		}
	}
	if _, err := resolved([]byte(`{}`)); err == nil {
		t.Error("a document with no rules was read")
	}
}

func TestThePresetIsBodyEmptyNever(t *testing.T) {
	t.Parallel()
	got, err := Commitlint{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{{Key: entry, Target: "source", Value: wire.Value(`["never"]`)}}})
	if err != nil || len(got.Files) != 1 || got.Files[0].Text != "{\n  \"rules\": {\n    \"body-empty\": [2, \"never\"]\n  }\n}\n" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestNoCodeOfTheProjectIsLoaded(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path, data string
		read       bool
	}{
		"json":              {".commitlintrc.json", `{"extends":["@commitlint/config-conventional"]}`, true},
		"a script":          {"commitlint.config.js", `export default {}`, false},
		"a local extends":   {".commitlintrc.json", `{"extends":"./x.js"}`, false},
		"a local plugin":    {"package.json", `{"commitlint":{"plugins":["../p"]}}`, false},
		"no commitlint key": {"package.json", `{"name":"x"}`, true},
	} {
		if got := unread(c.path, []byte(c.data)); (got == "") != c.read {
			t.Errorf("%s: %q", name, got)
		}
	}
}
