package main

import (
	_ "embed"
	"strings"
)

// rulesText is agnix 0.62.0's rules, one a line: the id, the level it reports at, and the category keys of
// [rules] that turn it off ("-" where none does). The ids and categories are those of its knowledge-base/rules.json;
// the category keys follow its config/rule_filter.rs; the level is the highest its source emits the rule at, and,
// where the source passes the id in a variable, the one the rule's severity there stands for (HIGH error, MEDIUM
// warning, LOW info).
//
//go:embed rules.txt
var rulesText string

type rule struct {
	level      string
	categories []string
}

var rules = func() map[string]rule {
	out := map[string]rule{}
	for _, line := range strings.Split(strings.TrimSpace(rulesText), "\n") {
		f := strings.Fields(line)
		r := rule{level: f[1]}
		if f[2] != "-" {
			r.categories = strings.Split(f[2], ",")
		}
		out[f[0]] = r
	}
	return out
}()

// wholeFolder are the rules agnix runs only when it walks a folder. The plugin's run names files, so it cannot report
// them.
var wholeFolder = map[string]bool{
	"AGM-008": true, "AGM-009": true, "AS-025": true, "VER-001": true, "XP-004": true, "XP-005": true, "XP-006": true,
}
