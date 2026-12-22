package main

import (
	"strings"
	"testing"
)

// TestEveryFixtureCounted holds that a run is one only where cspell read every fixture. Risk: cspell leaves an ignored
// path out of its count without calling it skipped, so the file reads as clean.
func TestEveryFixtureCounted(t *testing.T) {
	clean := string(read(t, bundle, "testdata", "cases", "17-findings", "request.json"))
	for name, files := range map[string]string{
		"one of two read":      `\"files\": 1,`,
		"more read than named": `\"files\": 3,`,
		"no count":             ``,
	} {
		req := strings.Replace(clean, `\"files\": 2,`, files, 1)
		got := string(answer(t, []byte(req)))
		if req == clean || !strings.Contains(got, `"ran":false`) {
			t.Errorf("%s: %s", name, got)
		}
	}
}
