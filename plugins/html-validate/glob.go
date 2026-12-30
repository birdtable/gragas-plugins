package main

import (
	"regexp"
	"slices"
	"strings"
)

// glob.go is whether a probed file lies in an entry's scope.

// inScope says whether file lies inside files, where any are given, and outside exempt.
func inScope(files, exempt []string, file string) bool {
	within := func(globs []string) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return globPattern(glob).MatchString(file) })
	}
	return (len(files) == 0 || within(files)) && !within(exempt)
}

// globPattern is a glob as a pattern: **, *, ? and a list in braces.
func globPattern(glob string) *regexp.Regexp {
	said := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`, `\?`, `[^/]`).Replace(regexp.QuoteMeta(strings.ReplaceAll(strings.TrimPrefix(glob, "./"), `\`, "")))
	said = braces.ReplaceAllStringFunc(said, func(list string) string {
		return "(?:" + strings.ReplaceAll(list[2:len(list)-2], ",", "|") + ")"
	})
	// every other character is quoted
	return regexp.MustCompile("^" + said + "$")
}

// braces is a list in braces, as QuoteMeta writes it.
var braces = regexp.MustCompile(`\\\{[^{}\\]*(?:\\[^{}][^{}\\]*)*\\\}`)
