package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rules listed (rules.go) are those of spectral-rulesets 1.23.1, and the codes of spectral's own those of
// spectral-core 1.24.1. The CLI asks for both by a range, so a round asks the program that runs: a ruleset of
// ours imports what it loaded and has a rule report the names, over a document of no format spectral knows.
// The CLI gives such an import its own loaded module. Where that document draws no unrecognized-format, a
// document no rule read would pass as clean.
const (
	guardRule    = "gragas-guard"
	guardName    = "gragas-spectral-guard.mjs"
	guardDocName = "gragas-spectral-guard.json"
	guardDoc     = `{"gragas": "guard"}` + "\n"
	guardText    = `import { oas } from "@stoplight/spectral-rulesets";
import * as functions from "@stoplight/spectral-functions";

export default {
  extends: [oas],
  rules: {
    "gragas-guard": {
      given: "$",
      severity: "info",
      then: {
        function: () => [{ message: JSON.stringify({ rules: Object.keys(oas.rules), functions: Object.keys(functions) }) }],
      },
    },
  },
};
`
)

// guardRun is the run that asks, the first of a round.
func guardRun() *wire.Run {
	return &wire.Run{Program: program, Level: wire.LevelSandboxed, Place: []wire.File{
		{Path: guardName, Data: wire.Bytes{Data: []byte(guardText)}},
		{Path: guardDocName, Data: wire.Bytes{Data: []byte(guardDoc)}},
	}, Argv: argv(settings{name: guardName}, "{scratch}/"+guardDocName)}
}

// guarded is why the program that ran is not the one the rules listed are of, or nothing when it is.
func guarded(run *wire.Result, dir string) string {
	const lead = "spectral was not shown to hold the rules listed: "
	if run == nil {
		return lead + "it was not asked for them"
	}
	got, why := report(run, dir)
	if why != "" {
		return lead + why
	}
	var has struct{ Rules, Functions []string }
	var unread bool
	for _, v := range got {
		switch v.Code {
		case unrecognized:
			unread = true
		case guardRule:
			if err := json.Unmarshal([]byte(v.Message), &has); err != nil {
				return lead + "its answer is no list of names"
			}
		}
	}
	if len(has.Rules) == 0 {
		return lead + "it named none"
	}
	functions := slices.DeleteFunc(has.Functions, func(n string) bool { return n == "default" })
	var differs []string
	for _, c := range []struct {
		kind      string
		has, want []string
	}{
		{"rule", has.Rules, slices.Sorted(maps.Keys(oasRules))},
		{"function", functions, core},
	} {
		for _, n := range c.want {
			if !slices.Contains(c.has, n) {
				differs = append(differs, "it has no "+c.kind+" "+n)
			}
		}
		for _, n := range c.has {
			if !slices.Contains(c.want, n) {
				differs = append(differs, "it has the "+c.kind+" "+n+", which is not listed")
			}
		}
	}
	if len(differs) != 0 {
		slices.Sort(differs)
		return fmt.Sprintf("%s%s (the list is that of spectral-rulesets 1.23.1)", lead, strings.Join(differs, ", "))
	}
	if !unread {
		return "spectral-core reported no " + unrecognized + " for a document of no known format, so a document no rule read would pass (the plugin is made for spectral-core 1.24.1)"
	}
	return ""
}
