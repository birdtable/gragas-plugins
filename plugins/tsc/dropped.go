package main

import (
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refuseDropped refuses a build that leaves an entry out: an entry the plugin cannot switch on as the rulebook states
// it is refused by name, never dropped with a note. The declarative writer's note names the rule and the entry.
func refuseDropped(notDone []wire.NotDone) error {
	for _, n := range notDone {
		note := n.Rule + ": " + n.Why
		if strings.Contains(note, " is not written: ") || strings.Contains(note, " is not shipped: ") {
			return plugin.Refusedf("/entries", "%s", note)
		}
	}
	return nil
}
