package main

import (
	"fmt"
	"regexp"
	"testing"
)

// TestTheVersionPatternReadsWhatGoReleaserPrints: GoReleaser 2 prints its name in large letters first, and gragas reads
// the first line alone where a program has no version_pattern.
func TestTheVersionPatternReadsWhatGoReleaserPrints(t *testing.T) {
	programs, _ := manifest(t)["programs"].([]any)
	program, _ := programs[0].(map[string]any)
	pattern, _ := program["version_pattern"].(string)
	if pattern == "" {
		t.Fatal("the program has no version_pattern")
	}
	for printed, want := range map[string]string{"2.20.7": "2.20.7", "v2.20.7": "2.20.7", "2.20.7-rc1": "2.20.7-rc1"} {
		banner := "  ____\n / ___| ___\n\ngoreleaser: Release engineering, simplified.\n\n" +
			fmt.Sprintf("GitVersion:    %s\nGitCommit:     unknown\n", printed)
		got := regexp.MustCompile(pattern).FindStringSubmatch(banner)
		if len(got) != 2 || got[1] != want {
			t.Errorf("%s: read %q, want %q", printed, got, want)
		}
	}
}
