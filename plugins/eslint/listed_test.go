package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// TestListedRulesFile: _pnpm/listed_rules.json says what the lists here say. The pnpm test holds that file to the
// installed packages, so the two together hold the lists to them. The tanstack rule of typedElsewhere is not in the
// file, since its package says of no rule that it needs types.
func TestListedRulesFile(t *testing.T) {
	type plugin struct {
		Version string   `json:"version"`
		Rules   []string `json:"rules"`
		Typed   []string `json:"typed"`
	}
	lists := []struct{ pkg, prefix, rules string }{
		{"@eslint-react/eslint-plugin", scopeMark + "eslint-react", reactRules},
		{"@tanstack/eslint-plugin-query", scopeMark + "tanstack/query", tanstackRules},
		{"@vitest/eslint-plugin", "vitest", vitestRules},
	}
	want := map[string]plugin{}
	for _, l := range lists {
		p := plugin{Rules: strings.Fields(l.rules), Typed: []string{}}
		slices.Sort(p.Rules)
		for _, table := range tables {
			if table.prefix == l.prefix {
				p.Version = table.release
			}
		}
		if l.pkg != "@tanstack/eslint-plugin-query" {
			for _, key := range typedElsewhere {
				if name, ok := strings.CutPrefix(key, l.prefix+"/"); ok {
					p.Typed = append(p.Typed, name)
				}
			}
		}
		slices.Sort(p.Typed)
		want[l.pkg] = p
	}
	var text bytes.Buffer
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(want); err != nil {
		t.Fatal(err)
	}
	held, err := os.ReadFile("_pnpm/listed_rules.json")
	if err != nil || string(held) != text.String() {
		t.Fatalf("_pnpm/listed_rules.json is not what the lists say (%v); it should be:\n%s", err, text.String())
	}
}
