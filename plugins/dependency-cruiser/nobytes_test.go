package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARunWhoseConfigCameWithoutItsBytesIsRefused: the engine sends a config file of more than 1 MiB without them, and
// no check of what it reaches could then be made, while dependency-cruiser would load the file.
func TestARunWhoseConfigCameWithoutItsBytesIsRefused(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	req := planRequest(wire.Config{Path: ".dependency-cruiser.js"})
	req.For, req.Fixtures = wire.ForRun, []string{"a.js"}
	_, err = p.Plan(req)
	var refused *wire.Error
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), ".dependency-cruiser.js") {
		t.Errorf("got %v, want a refusal that names .dependency-cruiser.js", err)
	}
}
