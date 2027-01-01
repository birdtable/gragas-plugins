package main

import (
	"regexp"
	"testing"
)

// TestTheVersionPatternReadsWhatGoPrints: `go version` writes the number straight after the word go, and gragas finds
// no version in that form where a program has no version_pattern.
func TestTheVersionPatternReadsWhatGoPrints(t *testing.T) {
	programs, _ := manifest(t)["programs"].([]any)
	program, _ := programs[0].(map[string]any)
	pattern, _ := program["version_pattern"].(string)
	if pattern == "" {
		t.Fatal("the program has no version_pattern")
	}
	re := regexp.MustCompile(pattern)
	if re.NumSubexp() != 1 {
		t.Fatalf("%d groups", re.NumSubexp())
	}
	// "" is a line the pattern does not match, so gragas refuses the program.
	for printed, want := range map[string]string{
		"go version go1.27.5 linux/amd64\n":                       "1.27.5",
		"go version go1.27.5 X:nocoverageredesign darwin/arm64\n": "1.27.5",
		"go version go1.28rc1 linux/amd64\n":                      "",
		"go version go1.28.0rc1 linux/amd64\n":                    "",
		"go version devel go1.28-0123abc linux/amd64\n":           "",
	} {
		got := ""
		if m := re.FindStringSubmatch(printed); m != nil {
			got = m[1]
		}
		if got != want {
			t.Errorf("%q: read %q, want %q", printed, got, want)
		}
	}
}
