package main

import (
	"reflect"
	"testing"
)

// TestWaiveComment holds the suppression comment gragas waive prints for eslint: the tool's own form, citing the waiver.
func TestWaiveComment(t *testing.T) {
	want := map[string]any{"comment": "// eslint-disable-next-line {entry} -- gragas waiver {waiver}"}
	if got := manifest(t)["waive"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("manifest.json's waive is %v, want %v", got, want)
	}
}
