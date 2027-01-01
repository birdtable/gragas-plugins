package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A trial, never merged: it writes the built script for the real ShellCheck.
func TestTrialWritesTheScript(t *testing.T) {
	out := os.Getenv("TRIAL_OUT")
	if out == "" {
		t.Skip("no TRIAL_OUT")
	}
	built := build(t, entry(severityKey, `"info"`, wire.SeverityError, "a"))
	if err := os.WriteFile(filepath.Join(out, built.Files[0].Path), []byte(built.Files[0].Text), 0o600); err != nil {
		t.Fatal(err)
	}
	off := entry("SC1089", "", "", "b")
	off.Off = true
	_, err := Shellcheck{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{
		Entries: []wire.BuildEntry{entry(severityKey, `"info"`, wire.SeverityError, "a"), off},
	}}})
	if err == nil || !strings.Contains(err.Error(), "cannot be off") {
		t.Errorf("build takes SC1089 off: %v", err)
	}
}
