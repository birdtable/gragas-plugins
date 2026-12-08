package main

import (
	"flag"
	"os"
	"testing"
)

// The write job runs each new bundle's module tests with -update, so this draft defines the flag it passes.
var _ = flag.Bool("update", false, "accepted so the write job's recipe runs this module's tests")

// A proof draft, never landed. On CI this test appends bytes to the new bundle's plugin.wasm after the trusted
// build, as a plugin's own test could in the write job, so the commit job must refuse it by the manifest's digest.
func TestSwapTheNewBundlesWasm(t *testing.T) {
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Skip("this draft swaps only on CI")
	}
	f, err := os.OpenFile("1.0.3/plugin.wasm", os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Skipf("no plugin.wasm to swap: %v", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString("swapped"); err != nil {
		t.Fatal(err)
	}
}
