package main

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative/harness"
)

// TestTheSdkReadsTheManifest: `gragas plugin test` reads a tool's manifest alone, so this holds the harness manifest
// to the contract the SDK carries, and refuses the same manifest under the contract before it.
func TestTheSdkReadsTheManifest(t *testing.T) {
	raw, err := os.ReadFile("1.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := harness.ReadHarness(raw); err != nil {
		t.Fatalf("the SDK refuses the manifest: %v", err)
	}
	old := strings.Replace(string(raw), `"contract": 4`, `"contract": 3`, 1)
	if old == string(raw) {
		t.Fatal("nothing was planted")
	}
	if _, err := harness.ReadHarness([]byte(old)); err == nil {
		t.Error("contract 3 passes")
	}
}
