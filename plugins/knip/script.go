package main

import (
	_ "embed"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const scriptName = "run.mjs"

// script is the run's start script, which every build writes.
//
//go:embed run.mjs
var script string

const productionAt = "\nconst PRODUCTION = "

// started is the script, with the second run where the project asks for it.
func started(production bool) string {
	if !production {
		return script
	}
	return strings.Replace(script, productionAt+"false\n", productionAt+"true\n", 1)
}

// isScript says whether text is the script as build writes it.
func isScript(text string) bool { return text == started(false) || text == started(true) }

// withoutScript is the config of a request without the start script, which gragas hands over with the other built
// files and which says nothing of a rule. One that build did not write is refused.
func withoutScript(config []wire.Config) ([]wire.Config, error) {
	for i, c := range config {
		if path.Base(c.Path) == scriptName && (c.Data == nil || !isScript(string(c.Data.Raw()))) {
			return nil, plugin.Refusedf(fmt.Sprintf("/config/%d", i), "%s is not the script build writes", c.Path)
		}
	}
	return slices.DeleteFunc(slices.Clone(config), func(c wire.Config) bool { return path.Base(c.Path) == scriptName }), nil
}
