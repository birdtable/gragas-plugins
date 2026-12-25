package main

import (
	_ "embed"
	"strings"
)

// rulesText is the rules of markdownlint 0.42.0, the library markdownlint-cli2 0.24.0 runs: one line a rule, its
// names (the MD number first) and its tags, as the library's lib/rules.mjs lists them. A test holds its digest.
//
//go:embed rules.txt
var rulesText string

// ruleIDs is every rule's MD number, in order, and aliases is what a config key may name, upper case: a rule's MD
// number, one of its other names, or a tag, which names every rule under it.
func ruleTable() (ruleIDs []string, aliases map[string][]string) {
	aliases = map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(rulesText), "\n") {
		names, tags, _ := strings.Cut(strings.TrimSpace(line), " ")
		all := strings.Split(names, ",")
		id := all[0]
		ruleIDs = append(ruleIDs, id)
		for _, n := range append(all, strings.Split(tags, ",")...) {
			aliases[strings.ToUpper(n)] = append(aliases[strings.ToUpper(n)], id)
		}
	}
	return ruleIDs, aliases
}
