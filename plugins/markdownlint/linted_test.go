package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestLinted holds a run to the number of files it was given. Risk: a file markdownlint passes over reads as clean.
func TestLinted(t *testing.T) {
	run := &wire.Result{Stdout: &wire.Bytes{Data: []byte("Linting: 1 file\nSummary: 0 issues in 0 files\n")}}
	if !linted(run, 1) || linted(run, 2) || linted(&wire.Result{}, 1) {
		t.Error("the count of files linted is not held to the number named")
	}
}
