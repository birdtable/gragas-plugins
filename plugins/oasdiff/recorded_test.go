package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestRecordedCases replays every case in testdata/cases, whether cases() lists it or not: the answer is the saved one,
// a second run gives the same bytes, and a field the contract does not know changes nothing.
func TestRecordedCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	value := func(t *testing.T, b []byte) any {
		t.Helper()
		var v any
		if err := json.Unmarshal(b, &v); err != nil {
			t.Fatalf("not JSON: %v: %s", err, b)
		}
		return v
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req, err := os.ReadFile(filepath.Join(d, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(d, "response.json"))
			if err != nil {
				t.Fatal(err)
			}
			got := answer(t, req)
			if !reflect.DeepEqual(value(t, got), value(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes")
			}
			env, ok := value(t, req).(map[string]any)
			if !ok {
				t.Fatalf("the request is no object")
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
