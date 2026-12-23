package main

import (
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// commentEndsItsLine refuses a comment line of a rules.yml that holds a line end YAML knows besides the line's own: a
// CR, U+0085, U+2028 or U+2029. A comment line is one that begins with "#" after what strings.TrimSpace takes off,
// which is how the SDK's split of a rules.yml into documents finds one. That split also takes a "---" line with a
// comment as the marker alone, so the "#" is looked for behind a leading "---" too. If the SDK's way changes, this has
// to follow.
func commentEndsItsLine(at, text string) error {
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(line, "---")), "#") && strings.ContainsAny(line, "\r\u0085\u2028\u2029") {
			return plugin.Refusedf(at, "%s line %d is a comment that holds another line end: a comment ends where its line does", rulesFile, i+1)
		}
	}
	return nil
}
