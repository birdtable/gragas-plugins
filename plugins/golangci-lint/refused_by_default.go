package main

import (
	"fmt"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// depguard with no list of its own refuses every import that is not of the standard library, so an entry that is on
// with nothing that gives it a list is refused: leaving it off would read as no findings.
const listed = "depguard"

// refuseUnlisted refuses the first entry of depguard that is on where the settings hold no list for it.
func (s settings) refuseUnlisted(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if e.Key == listed && e.Severity != "off" && !s.hasList() {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%s: %s cannot be switched on, since neither %s nor its options give it a list, and with none it refuses every import that is not of the standard library", e.Rules[0], listed, settingsInput)
		}
	}
	return nil
}

// hasList reports whether linters.settings.depguard.rules names a list.
func (s settings) hasList() bool {
	root, err := document(s.text)
	if err != nil {
		return false
	}
	rules := root
	for _, key := range []string{"linters", "settings", listed, "rules"} {
		if rules == nil || rules.Kind != yaml.MappingNode {
			return false
		}
		rules = child(rules, key)
	}
	return rules != nil && rules.Kind == yaml.MappingNode && len(rules.Content) > 0
}
