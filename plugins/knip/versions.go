package main

import (
	"slices"

	"golang.org/x/mod/semver"
)

// The plugin serves knip releases that differ in two things it writes. A release is given only what it knows: knip
// ends its whole run on an issue type or a flag it does not know.
const (
	subpathsSince     = "6.45.0" // the issue type subpaths
	suppressionsSince = "6.55.0" // the flag --no-suppressions
)

// atLeast is whether version is first or newer.
func atLeast(version, first string) bool { return semver.Compare("v"+version, "v"+first) >= 0 }

// typesOf are the issue types of a release.
func typesOf(version string) []string {
	if atLeast(version, subpathsSince) {
		return issueTypes
	}
	return slices.DeleteFunc(slices.Clone(issueTypes), func(t string) bool { return t == "subpaths" })
}
