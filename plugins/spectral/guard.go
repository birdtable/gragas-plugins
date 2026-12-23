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
// ours imports what it loaded and has a rule report each rule's name, recommended
// and severity and each function's name, over a document of no format spectral knows.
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
        function: () => {
          const level = (s) => (typeof s === "string" ? ["error", "warn", "info", "hint"].indexOf(s) : (s ?? 1));
          const rules = Object.entries(oas.rules).map(([name, r]) => [name, [r.recommended !== false, level(r.severity)]]);
          return [{ message: JSON.stringify({ rules: Object.fromEntries(rules), functions: Object.keys(functions) }) }];
        },
      },
    },
  },
};
`
)

// reported is what the program says of one of its rules: the JSON pair [recommended, severity].
type reported struct {
	recommended bool
	severity    int
}

func (r *reported) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&r.recommended, &r.severity})
}

// names is how two lists of one kind differ.
func names(kind string, has, want []string) []string {
	var out []string
	for _, n := range want {
		if !slices.Contains(has, n) {
			out = append(out, "it has no "+kind+" "+n)
		}
	}
	for _, n := range has {
		if !slices.Contains(want, n) {
			out = append(out, "it has the "+kind+" "+n+", which is not listed")
		}
	}
	return out
}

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
	var has struct {
		Rules     map[string]reported
		Functions []string
	}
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
	want := map[string]reported{}
	for name, b := range oasRules {
		want[name] = reported(b)
	}
	var differs []string
	rules := names("rule", slices.Sorted(maps.Keys(has.Rules)), slices.Sorted(maps.Keys(want)))
	for _, n := range slices.Sorted(maps.Keys(want)) {
		h, ok := has.Rules[n]
		switch {
		case !ok:
		case h.recommended != want[n].recommended:
			rules = append(rules, fmt.Sprintf("its rule %s has recommended %v, not %v", n, h.recommended, want[n].recommended))
		case h.severity != want[n].severity:
			rules = append(rules, fmt.Sprintf("its rule %s has the severity %d, not %d", n, h.severity, want[n].severity))
		}
	}
	for _, c := range []struct {
		list    []string
		version string
	}{{rules, "spectral-rulesets 1.23.1"}, {names("function", functions, core), "spectral-functions 1.11.1"}} {
		if len(c.list) != 0 {
			slices.Sort(c.list)
			differs = append(differs, fmt.Sprintf("%s (the list is that of %s)", strings.Join(c.list, ", "), c.version))
		}
	}
	if len(differs) != 0 {
		return lead + strings.Join(differs, "; ")
	}
	if !unread {
		return "spectral-core reported no " + unrecognized + " for a document of no known format, so a document no rule read would pass (the plugin is made for spectral-core 1.24.1)"
	}
	return ""
}
