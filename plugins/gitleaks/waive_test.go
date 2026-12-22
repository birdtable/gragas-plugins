package main

import "testing"

// TestWaiveComment holds the suppression comment gragas waive prints for gitleaks: the tool's own form, citing the waiver.
func TestWaiveComment(t *testing.T) {
	const want = "// gitleaks:allow gragas waiver {waiver}"
	waive, _ := manifest(t)["waive"].(map[string]any)
	if waive["comment"] != want {
		t.Fatalf("manifest.json does not hold the waive comment %q: %v", want, waive)
	}
}
