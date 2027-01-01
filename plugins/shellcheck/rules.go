package main

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// severityKey is the entry whose value is the level from which every finding is reported; each other entry is a code.
const severityKey = "severity"

// levels are the severities of shellcheck, the one that reports least first.
var levels = []string{"error", "warning", "info", "style"}

// unread are the codes ShellCheck answers with for a script it cannot read or a shell it refuses.
var unread = []string{"SC1070", "SC1071", "SC1072", "SC1073", "SC1088", "SC1089"}

var codeForm = regexp.MustCompile(`^SC[0-9]{4}$`)

// optional are the codes of shellcheck 0.12.0's optional checks, by the name that switches each on. SC2154 is reported
// without one, and the check widens it to names in capitals.
var optional = map[string]string{
	"SC2002": "useless-use-of-cat", "SC2154": "check-unassigned-uppercase", "SC2230": "deprecate-which", "SC2243": "avoid-nullary-conditions",
	"SC2244": "avoid-nullary-conditions", "SC2248": "quote-safe-variables", "SC2249": "add-default-case",
	"SC2250": "require-variable-braces", "SC2292": "require-double-brackets", "SC2310": "check-set-e-suppressed",
	"SC2311": "check-set-e-suppressed", "SC2312": "check-extra-masked-returns", "SC2335": "avoid-negated-conditions",
	"SC2338": "require-double-equals",
}

type rules map[string]setting

func parseSetting(key, said string) (setting, bool) {
	var out setting
	if said != "off" {
		if key == severityKey {
			from, level, _ := strings.Cut(said, ":")
			out, said = setting{from: from}, level
			if !slices.Contains(levels, from) {
				return out, false
			}
		}
		out.level = wire.Severity(said)
		if out.level != wire.SeverityError && out.level != wire.SeverityWarning {
			return out, false
		}
	}
	if said == "off" && slices.Contains(unread, key) {
		return out, false
	}
	return out, key == severityKey || codeForm.MatchString(key)
}

// flags are those of the two calls of shellcheck, each none where it is not made: every finding from the severity up,
// and the codes on, whatever their level. The script and a plan both take them from here. No rc file and no
// .editorconfig is read, and no directive lowers the analysis.
func flags(set rules) [2][]string {
	var on, off, enable []string
	for _, key := range slices.Sorted(maps.Keys(set)) {
		switch {
		case key == severityKey:
		case set[key].level == "":
			off = append(off, key)
		default:
			on = append(on, key)
			if name := optional[key]; name != "" && !slices.Contains(enable, name) {
				enable = append(enable, name)
			}
		}
	}
	base := []string{"--norc", "--extended-analysis=full"}
	if len(enable) > 0 {
		base = append(base, "--enable="+strings.Join(enable, ","))
	}
	var out [2][]string
	if from := set[severityKey].from; from != "" {
		out[0] = append(slices.Clone(base), "--severity="+from)
		if len(off) > 0 {
			out[0] = append(out[0], "--exclude="+strings.Join(off, ","))
		}
	}
	// --include holds back the parser's messages as any other, and with no call from a severity up nothing else would
	// say that a script was not read.
	if len(on) > 0 && out[0] == nil {
		for _, code := range unread {
			if !slices.Contains(on, code) {
				on = append(on, code)
			}
		}
	}
	if len(on) > 0 {
		out[1] = append(slices.Clone(base), "--severity=style", "--include="+strings.Join(on, ","))
	}
	return out
}
