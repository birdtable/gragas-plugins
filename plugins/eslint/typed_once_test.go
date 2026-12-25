package main

import (
	"encoding/json"
	"testing"
)

// TestTheOneReadOfTypedRulesAnswersAsEachReadDid: needsTypes and typescriptHas answer, for every rule of
// typed_rules.json and for one it does not hold, what a parse of the file for that one question gives.
func TestTheOneReadOfTypedRulesAnswersAsEachReadDid(t *testing.T) {
	var doc struct {
		Rules map[string]bool `json:"rules"`
	}
	if err := json.Unmarshal(typedRulesFile, &doc); err != nil {
		t.Fatal(err)
	}
	names := []string{"no-such-rule"}
	for name := range doc.Rules {
		names = append(names, name)
	}
	if len(names) < 2 {
		t.Fatal("typed_rules.json holds no rule")
	}
	for _, name := range names {
		typed, known := doc.Rules[name]
		needs, err := needsTypes(scopeMark + "typescript-eslint/" + name)
		if err != nil || needs != (typed || !known) {
			t.Errorf("%s: needsTypes %v, %v; want %v", name, needs, err, typed || !known)
		}
		has, err := typescriptHas(name)
		if err != nil || has != known {
			t.Errorf("%s: typescriptHas %v, %v; want %v", name, has, err, known)
		}
	}
}
