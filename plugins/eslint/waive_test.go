package main

import (
	"os"
	"strings"
	"testing"
)

// TestWaiveComment holds the suppression comment gragas waive prints for eslint: the tool's own form, citing the waiver.
func TestWaiveComment(t *testing.T) {
	data, err := os.ReadFile("2.0.2/plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	const want = "  comment: \"// eslint-disable-next-line {entry} -- gragas waiver {waiver}\"\n"
	if !strings.Contains(string(data), "\nwaive:\n"+want) {
		t.Fatalf("plugin.yaml does not hold the waive comment %q", want)
	}
}
