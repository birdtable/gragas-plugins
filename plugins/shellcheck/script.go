package main

import (
	_ "embed"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// scriptName is the built file: the project's run, which the run line starts and the lock holds.
const scriptName = "run.sh"

// rulesHead begins the script's first line, which names what is set: gragas reads what a project has from the file the
// manifest's setting names, and that is the script.
const rulesHead = "# gragas rules:"

// body is the script under the lines of its flags.
//
//go:embed body.sh
var body string

// script is the file build writes: the line of rules, the flags of each call of shellcheck, and the body.
func script(rules rules) string {
	head := rulesHead
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		head += " " + key + "=" + rules[key].String()
	}
	calls := flags(rules)
	return head + "\n# shellcheck shell=sh\nfirst='" + strings.Join(calls[0], " ") + "'\nsecond='" + strings.Join(calls[1], " ") + "'\n" + body
}

// scriptRules are the rules a script names, read only where it is the one build writes for them: an edited script may
// check nothing at all.
func scriptRules(at, path, text string) (rules, error) {
	line, _, _ := strings.Cut(text, "\n")
	named, ok := strings.CutPrefix(line, rulesHead)
	out := rules{}
	for _, word := range strings.Fields(named) {
		key, said, _ := strings.Cut(word, "=")
		set, good := parseSetting(key, said)
		ok = ok && good
		out[key] = set
	}
	if !ok || len(out) == 0 || text != script(out) {
		return nil, plugin.Unreadablef(at, "%s is not the script build writes", path)
	}
	return out, nil
}

// setting is what is set of one entry: its level, "" where it is off, and for the severity entry the lowest level of a
// finding that is reported.
type setting struct {
	level wire.Severity
	from  string
}

func (s setting) String() string {
	switch {
	case s.level == "":
		return "off"
	case s.from != "":
		return s.from + ":" + string(s.level)
	}
	return string(s.level)
}
