package main

import (
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A Rego rule Conftest runs is a deny, violation or warn rule, or one of those names with a suffix (deny_no_latest).
// Conftest does not print the rule's name apart from the query in a result's metadata, so the plugin reads the heads
// of the policy files: a head stands at the start of a line, the name is followed by `[`, `contains`, `:=`, `=`, `if`
// or `{`, and a `default` line or a function (`deny_x(a)`) is not one. A head that is not at the start of a line is
// not found: that is the limit of reading a policy without Rego's parser, and the entries are what a project's own
// layout shows.
var (
	pkgRe  = regexp.MustCompile(`^\s*package\s+([A-Za-z_]\w*(?:\.[A-Za-z_]\w*)*)\s*$`)
	headRe = regexp.MustCompile(`^((deny|violation|warn)(?:_\w+)?)\s*(?:\[|contains\b|:=|=\s|if\b|\{)`)
)

type rule struct {
	name     string
	severity wire.Severity
}

// regoPackage is the package of blanked text: its first line that is not empty, or "" when that line is not a package
// line the plugin reads.
func regoPackage(blanked string) string {
	for _, line := range strings.Split(strings.TrimPrefix(blanked, "\ufeff"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if m := pkgRe.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			return m[1]
		}
		return ""
	}
	return ""
}

// withoutPackage is blanked text with the line regoPackage reads, its first that is not empty, turned to nothing. The
// line ends stay.
func withoutPackage(blanked string) string {
	lines := strings.Split(blanked, "\n")
	for i, line := range lines {
		if strings.TrimSpace(strings.TrimPrefix(line, "\ufeff")) != "" {
			lines[i] = ""
			break
		}
	}
	return strings.Join(lines, "\n")
}

// regoRules is the package of a policy file and its rules, in file order, and nothing of one blank cannot read.
func regoRules(text string) (string, []rule) {
	blanked, _, _ := blank(text)
	return regoPackage(blanked), heads(blanked)
}

// heads is the rules of blanked text, in file order.
func heads(blanked string) []rule {
	var rules []rule
	for _, line := range strings.Split(blanked, "\n") {
		if m := headRe.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			sev := wire.SeverityError
			if m[2] == "warn" {
				sev = wire.SeverityWarning
			}
			rules = append(rules, rule{m[1], sev})
		}
	}
	return rules
}
