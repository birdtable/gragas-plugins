package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
)

// TestRecordedCases replays every case in testdata/cases, whether cases() lists it or not: the answer is the saved one,
// a second run gives the same bytes, and a field the contract does not know changes nothing.
func TestRecordedCases(t *testing.T) {
	plugintest.Replay(t, New, filepath.Join(bundle, "testdata", "cases"), *update)
}

// TestNothingElseChangesAnAnswer: a second run gives the same bytes, and so does a
// request with a field the plugin does not know.
func TestNothingElseChangesAnAnswer(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req, err := os.ReadFile(filepath.Join(d, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			got := answer(t, req)
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes\n first: %s\nsecond: %s", got, again)
			}
			var env map[string]any
			if err := json.Unmarshal(req, &env); err != nil {
				t.Fatal(err)
			}
			env["unknown_extra"] = true
			if body, ok := env["body"].(map[string]any); ok {
				body["unknown_extra"] = true
			}
			extra, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}
