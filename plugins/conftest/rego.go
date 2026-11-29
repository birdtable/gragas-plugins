package main

import (
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A Rego rule Conftest runs is a deny, violation or warn rule, or one of those names with a suffix (deny_no_latest).
// Conftest does not print the rule's name apart from the query in a result's metadata, so the plugin reads the heads
// of the policy files: a head stands at the start of a line, the name is followed by `[`, `contains`, `:=`, `=`, `if`
// or `{`, and a `default` line or a function (`deny_x(a)`) is not one. A head inside a multi-line string or a block
// that is not at the start of a line is not found: that is the limit of reading a policy without Rego's parser, and
// the entries are what a project's own layout shows.
var (
	pkgRe  = regexp.MustCompile(`^package\s+([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*)\s*(?:#.*)?$`)
	headRe = regexp.MustCompile(`^((deny|violation|warn)(?:_\w+)?)\s*(?:\[|contains\b|:=|=\s|if\b|\{)`)
)

type rule struct {
	name     string
	severity wire.Severity
}

// regoRules is the package of a policy file and its rules, in file order.
func regoRules(text string) (string, []rule) {
	pkg := ""
	var rules []rule
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := pkgRe.FindStringSubmatch(line); m != nil && pkg == "" {
			pkg = m[1]
			continue
		}
		if m := headRe.FindStringSubmatch(line); m != nil {
			sev := wire.SeverityError
			if m[2] == "warn" {
				sev = wire.SeverityWarning
			}
			rules = append(rules, rule{m[1], sev})
		}
	}
	return pkg, rules
}
