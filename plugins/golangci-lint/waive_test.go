package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestWaiveComment holds the suppression comment gragas waive prints for golangci-lint: the tool's own form, citing the waiver.
func TestWaiveComment(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Waive struct {
			Comment string `json:"comment"`
		} `json:"waive"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if want := "//nolint:{entry} // gragas waiver {waiver}"; m.Waive.Comment != want {
		t.Fatalf("manifest.json waives with %q, want %q", m.Waive.Comment, want)
	}
}
