package main

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// golangci-lint refuses a file that holds severity.rules and no severity.default ("can't set severity rule option: no
// default severity defined"). The default is error, which is what a finding is without the block.

const (
	ruleRow     = `"rules":[{"linters":["gocritic"],"severity":"warning"}]`
	blockPreset = `{"version":"2","severity":{"default":"error",` + ruleRow + `}}`
)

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
