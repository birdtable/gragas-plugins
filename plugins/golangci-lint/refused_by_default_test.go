package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestDepguardIsSwitchedOnByAListAlone: with no list depguard refuses every import that is not of the standard
// library, so its entry is refused by rule and linter; with a list it is on, and the file holds the list.
func TestDepguardIsSwitchedOnByAListAlone(t *testing.T) {
	for name, c := range map[string]struct {
		settings string
		on       bool
	}{
		"no settings":   {"{}\n", false},
		"no rules":      {"linters:\n  settings:\n    depguard: {}\n", false},
		"an empty list": {"linters:\n  settings:\n    depguard:\n      rules: {}\n", false},
		"a list":        {"linters:\n  settings:\n    depguard:\n      rules:\n        main:\n          deny:\n            - pkg: os/exec\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			r, err := presetWith(t, c.settings, "errcheck", "depguard")
			if c.on {
				if err != nil || !strings.Contains(r.Files[0].Text, "os/exec") {
					t.Fatalf("want the list in the file, got %v and %+v", err, r)
				}
				return
			}
			var we *wire.Error
			if !errors.As(err, &we) || we.Path != "/entries/1/key" || !strings.Contains(we.Message, "r.depguard: depguard") {
				t.Errorf("want a refusal at /entries/1/key that names the rule and the linter, got %v", err)
			}
		})
	}
}
