package main

import (
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refuseDropped refuses a preset that leaves an entry out: an entry the plugin cannot switch on as the rulebook states
// it is refused by name, never dropped with a note. The declarative writer's note names the rule and the entry.
func refuseDropped(resp wire.PresetResponse) error {
	for _, n := range resp.Notes {
		if strings.Contains(n, " is not written: ") || strings.Contains(n, " is not shipped: ") {
			return plugin.Refusedf("/entries", "%s", n)
		}
	}
	return nil
}
