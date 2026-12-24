package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// golangci-lint refuses a file that holds severity.rules and no severity.default ("can't set severity rule option: no
// default severity defined"). The default is error, which is what a finding is without the block.

const (
	ruleRow     = `"rules":[{"linters":["gocritic"],"severity":"warning"}]`
	blockPreset = `{"version":"2","severity":{"default":"error",` + ruleRow + `}}`
)

// mergeOf is the merged text of project into preset, and the refusal where there is one.
func mergeOf(t *testing.T, preset, project string) (string, error) {
	t.Helper()
	resp, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
		Preset:  []wire.File{file(".golangci.yml", []byte(preset))},
		Project: []wire.File{file(".golangci.yml", []byte(project))}})
	if err != nil {
		return "", err
	}
	return resp.Files[0].Text, nil
}

// severityOf is the severity block of a written file.
func severityOf(t *testing.T, text string) (def string, rules int) {
	t.Helper()
	var doc struct {
		Severity struct {
			Default string
			Rules   []any
		}
	}
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Severity.Default, len(doc.Severity.Rules)
}

// TestThePresetAlwaysHasADefault: with a warning's row and with none.
func TestThePresetAlwaysHasADefault(t *testing.T) {
	for name, c := range map[string]struct {
		severity wire.Severity
		rows     int
	}{"a warning": {wire.SeverityWarning, 1}, "errors alone": {wire.SeverityError, 0}} {
		t.Run(name, func(t *testing.T) {
			r, err := preset(t, wire.PresetEntry{Key: "gomodguard_v2", Target: "source", Severity: c.severity, Rules: []string{"go.deps.1"}})
			if err != nil {
				t.Fatal(err)
			}
			if def, rows := severityOf(t, r.Files[0].Text); def != "error" || rows != c.rows {
				t.Errorf("the preset's severity has default %q and %d rows, want error and %d", def, rows, c.rows)
			}
		})
	}
}

// TestAProjectThatTakesTheDefaultAwayOrLowersItIsRefused: with or without a severity block in the rulebook's file.
func TestAProjectThatTakesTheDefaultAwayOrLowersItIsRefused(t *testing.T) {
	for name, c := range map[string]struct{ preset, project string }{
		"lowered":                      {blockPreset, `{"severity":{"default":"warning"}}`},
		"lowered with no block":        {`{"version":"2"}`, `{"severity":{"default":"warning"}}`},
		"the linter's own":             {blockPreset, `{"severity":{"default":"@linter"}}`},
		"a dotted, cased key":          {blockPreset, `{"Severity.Default":"info"}`},
		"a null default":               {blockPreset, `{"severity":{"default":null}}`},
		"an empty default":             {blockPreset, `{"severity":{"default":""}}`},
		"a null block":                 {blockPreset, `{"severity":null}`},
		"rules under dotted keys only": {blockPreset, `{"severity.rules":[{"linters":["gocritic"],"severity":"warning"}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := mergeOf(t, c.preset, c.project)
			var we *wire.Error
			if !errors.As(err, &we) || !strings.Contains(we.Message, "severity") {
				t.Fatalf("want a refusal naming severity, got %v: %s", err, m)
			}
		})
	}
}

// TestAProjectsRowThatLowersARulebookLinterIsRefused: the first row that matches wins and a linter bound as an error has
// none, so a row the project adds may name only linters that the rulebook does not have on.
func TestAProjectsRowThatLowersARulebookLinterIsRefused(t *testing.T) {
	const enabled = `{"version":"2","linters":{"enable":["errcheck","gocritic"]}`
	rows := enabled + `,"severity":{"default":"error",` + ruleRow + `}}`
	own := `{"linters":["gocritic"],"severity":"warning"}`
	for name, c := range map[string]struct{ preset, project string }{
		"after the rulebook's rows": {rows, `{"severity":{"rules":[` + own + `,{"linters":["errcheck"],"severity":"info"}]}}`},
		"where the preset has none": {enabled + `}`, `{"severity":{"rules":[{"linters":["ErrCheck"],"severity":"info"}]}}`},
		"a standard linter":         {enabled + `}`, `{"severity":{"rules":[{"linters":["govet"],"severity":"info"}]}}`},
		"by path alone":             {rows, `{"severity":{"rules":[` + own + `,{"path":"_test","severity":"info"}]}}`},
		"a linters that is no list": {rows, `{"severity":{"rules":[` + own + `,{"linters":"errcheck","severity":"info"}]}}`},
		"a row that is no mapping":  {rows, `{"severity":{"rules":[` + own + `,"info"]}}`},
		"rules that are not a list": {enabled + `}`, `{"severity":{"rules":{"linters":["errcheck"]}}}`},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := mergeOf(t, c.preset, c.project)
			var we *wire.Error
			if !errors.As(err, &we) || !strings.Contains(we.Message, "severity.rules") {
				t.Fatalf("want a refusal naming severity.rules, got %v: %s", err, m)
			}
		})
	}
	if _, err := mergeOf(t, rows, `{"severity":{"default":"error","rules":[`+own+`,{"linters":["revive"],"severity":"info"}]}}`); err != nil {
		t.Errorf("a row for a linter of the project's own is refused: %v", err)
	}
}
