package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// markdownlint-cli2 has no record.json, so its plan is written here, and held to the lock and the bundle.
func TestAskTheVersionPlanIsHeldToTheLockAndTheBundle(t *testing.T) {
	root := filepath.Join("..", "..")
	p, err := versionPlan(root, "markdownlint-cli2")
	if err != nil || !p.Pin.Npm || p.Calls.Tool != "markdownlint-cli2" || p.Calls.Version == "" {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p.Bundle), "plugin.json")); err != nil {
		t.Fatal(err)
	}
	// knip's floor moved since a run last showed its version read.
	if p, err := versionPlan(root, "knip"); err != nil || !p.Pin.Npm || p.Calls.Version != "6.56.0" {
		t.Fatalf("%+v, %v", p, err)
	}
	if _, err := versionPlan(root, "vale"); !errors.Is(err, errNoPin) {
		t.Fatalf("a tool the tree pins no program of: %v", err)
	}
}
