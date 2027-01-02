package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A trial's file, not to be merged. TestTrialWritesTheBuiltFiles builds the committed build cases for the release
// TRIAL_VERSION names and writes each answer under TRIAL_OUT, for the test under _npm to run with that release.
func trialCase(t *testing.T, bundle, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", name, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Body json.RawMessage }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(file.Body, into); err != nil {
		t.Fatal(err)
	}
}

func trialWrite(t *testing.T, name string, answer any) {
	t.Helper()
	data, err := json.Marshal(map[string]any{"ok": answer})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(os.Getenv("TRIAL_OUT"), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "response.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("%s: %s", name, data)
}

func TestTrialWritesTheBuiltFiles(t *testing.T) {
	version := os.Getenv("TRIAL_VERSION")
	if version == "" || os.Getenv("TRIAL_OUT") == "" {
		t.Skip("the trial's words are not set")
	}
	for _, name := range []string{"30-build", "58-build"} {
		var req wire.BuildRequest
		trialCase(t, "4.0.0", name, &req)
		req.ToolVersion = version
		out, err := Knip{}.Build(req)
		if err != nil {
			t.Fatal(err)
		}
		trialWrite(t, name, out)
	}
}
