package main

import (
	"encoding/json"
	"errors"
	"testing"
)

// suppressed counts a suppressions file as the manifest's baseline says: into each member at each step of "each",
// then the number at "count" of every entry. It is the walk gragas documents for a tool's own baseline file, held
// here to the manifest's words alone.
func suppressed(how map[string]any, data string) (int, error) {
	var root any
	if err := json.Unmarshal([]byte(data), &root); err != nil {
		return 0, err
	}
	entries := []any{root}
	for _, step := range how["each"].([]any) {
		if step != "*" {
			return 0, errors.New("a step that is not *")
		}
		var next []any
		for _, e := range entries {
			m, ok := e.(map[string]any)
			if !ok {
				return 0, errors.New("a value on the way is no mapping")
			}
			for _, v := range m {
				next = append(next, v)
			}
		}
		entries = next
	}
	total := 0
	for _, e := range entries {
		for _, key := range how["count"].([]any) {
			m, ok := e.(map[string]any)
			if !ok {
				return 0, errors.New("an entry is no mapping")
			}
			e = m[key.(string)]
		}
		n, ok := e.(float64)
		if !ok {
			return 0, errors.New("a count is no number")
		}
		total += int(n)
	}
	return total, nil
}

// TestBaselineCountsSuppressions: the manifest's baseline reads ESLint's suppressions file, file then rule then
// count. Risk: a path that reaches nothing, or the wrong level, so a growing file counts the same.
func TestBaselineCountsSuppressions(t *testing.T) {
	m := manifest(t)
	how, ok := m["baseline"].(map[string]any)
	if !ok || how["format"] != "json" {
		t.Fatalf("plugin.json holds no json baseline: %v", m["baseline"])
	}
	needs, _ := m["needs"].([]any)
	named := false
	for _, n := range needs {
		named = named || n == "tool-baseline"
	}
	if !named {
		t.Errorf("a manifest with a baseline needs tool-baseline: %v", needs)
	}
	made := `{"src/a.js":{"no-var":{"count":2},"eqeqeq":{"count":1}},"src/b.ts":{"no-var":{"count":4}}}`
	if n, err := suppressed(how, made); err != nil || n != 7 {
		t.Errorf("counted %d (%v), want 7", n, err)
	}
	if n, err := suppressed(how, `{}`); err != nil || n != 0 {
		t.Errorf("an emptied file counted %d (%v), want 0", n, err)
	}
	for _, other := range []string{`[{"ruleId":"no-var"}]`, `{"src/a.js":{"no-var":2}}`, `{"src/a.js":{"no-var":{}}}`, ``} {
		if n, err := suppressed(how, other); err == nil {
			t.Errorf("%q counted %d, want a refusal", other, n)
		}
	}
}
