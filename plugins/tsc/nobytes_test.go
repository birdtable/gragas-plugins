package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARunWhoseConfigCameWithoutItsBytesIsRefused: the engine sends a config file of more than 1 MiB without them, and
// no check of what it reaches could then be made, while tsc would read the file.
func TestARunWhoseConfigCameWithoutItsBytesIsRefused(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	// A plan for a config reads the config's bases before the SDK sees the request, so the refusal comes before that.
	for _, use := range []wire.For{wire.ForRun, wire.ForConfig} {
		_, err = p.Plan(wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "6.0.3", Scratch: "{scratch}", Have: []wire.Result{}, Config: []wire.Config{{Path: "tsconfig.json"}}},
			For:      use, Target: "source", Fixtures: []string{"a.ts"},
		})
		var refused *wire.Error
		if !errors.As(err, &refused) || !strings.Contains(err.Error(), "tsconfig.json was sent without its bytes") {
			t.Errorf("%v: got %v, want a refusal that names tsconfig.json", use, err)
		}
	}
}

// TestAConfigWithoutItsBytesIsRefusedBeforeAnyBaseIsAskedFor: the first config extends a base, which a plan for a
// config reads in a round of its own, and the second came without its bytes.
func TestAConfigWithoutItsBytesIsRefusedBeforeAnyBaseIsAskedFor(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	res, err := p.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "6.0.3", Scratch: "{scratch}", Have: []wire.Result{}, Config: []wire.Config{
			{Path: "tsconfig.json", Data: &wire.Bytes{Data: []byte(`{"extends": "./base.json"}`)}},
			{Path: "other.json"},
		}},
		For: wire.ForConfig, Target: "source", Fixtures: []string{"a.ts"},
	})
	var refused *wire.Error
	if !errors.As(err, &refused) || !strings.Contains(err.Error(), "other.json was sent without its bytes") {
		t.Errorf("got %+v, %v, want a refusal that names other.json", res.Steps, err)
	}
}
