package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestNoProgressRefused holds that noProgress is refused. Risk: it takes away the count of files linted, which the
// run is held to.
func TestNoProgressRefused(t *testing.T) {
	config := []wire.Config{{Path: ".markdownlint-cli2.jsonc", Data: &wire.Bytes{Data: []byte(`{"noProgress":true}`)}}}
	if _, err := readConfig(config); err == nil {
		t.Error("noProgress is not refused")
	}
}
