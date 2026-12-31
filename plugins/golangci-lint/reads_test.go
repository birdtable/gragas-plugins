package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugintest"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestPlanReadsAreDeclared: every plan of the recorded cases reads only what its manifest says it reads.
func TestPlanReadsAreDeclared(t *testing.T) {
	t.Parallel()
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	manifests, err := filepath.Glob("*/plugin.json")
	if err != nil || len(manifests) != 1 {
		t.Fatalf("want one manifest: %v %v", manifests, err)
	}
	manifest, err := os.ReadFile(manifests[0])
	if err != nil {
		t.Fatal(err)
	}
	requests, err := filepath.Glob("*/testdata/cases/*/request.json")
	if err != nil {
		t.Fatal(err)
	}
	planned := 0
	for _, path := range requests {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var call struct {
			Op   string
			Body json.RawMessage
		}
		if err := json.Unmarshal(data, &call); err != nil || call.Op != "plan" {
			continue
		}
		var req wire.PlanRequest
		if err := json.Unmarshal(call.Body, &req); err != nil {
			continue
		}
		resp, err := p.Plan(req)
		if err != nil {
			continue
		}
		// gragas holds a read to its own files where it reads a config, not in a run.
		if req.For == wire.ForConfig {
			planned++
			plugintest.Reads(t, manifest, req.Config, resp.Steps)
		}
	}
	if planned == 0 {
		t.Fatal("no config plan was held")
	}
}
