package main

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// recorded reads a request as gragas 49c99d4398241cf4c1d3efd7d2ee14164a64d54a sends it in check: the body of the
// named file, with no member the wire does not know. Only the first round of plan is recorded, and one package: later
// rounds and a second package are not covered here.
func recorded(t *testing.T, name, op string, body any) {
	t.Helper()
	text, err := os.ReadFile("testdata/gragas-49c99d43/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var request struct {
		Op       string          `json:"op"`
		Contract int             `json:"contract"`
		Features []string        `json:"features"`
		Body     json.RawMessage `json:"body"`
	}
	if err := json.Unmarshal(text, &request); err != nil {
		t.Fatal(err)
	}
	if request.Op != op {
		t.Fatalf("%s asks %q, not %q", name, request.Op, op)
	}
	d := json.NewDecoder(bytes.NewReader(request.Body))
	d.DisallowUnknownFields()
	if err := d.Decode(body); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

// TestGragasOwnRequests: the plugin refuses none of gragas's own requests and writes the config file they ask for.
// No compare is recorded. The rules bound are the rulebook's at bede179c.
func TestGragasOwnRequests(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("plan", func(t *testing.T) {
		var r wire.PlanRequest
		recorded(t, "01-plan.json", "plan", &r)
		if _, err := p.Plan(r); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("entries", func(t *testing.T) {
		var r wire.EntriesRequest
		recorded(t, "02-entries.json", "entries", &r)
		// The recorded config imports the built file, and the recorded request holds no read of it (have is empty):
		// the config is refused there. Asked here is that the request decodes and that the plugin asks for that file.
		if _, err := p.Entries(r); err == nil || !strings.Contains(err.Error(), "which is not among the tracked files of its folder") {
			t.Fatal(err)
		}
	})
	t.Run("build", func(t *testing.T) {
		var r wire.BuildRequest
		recorded(t, "03-build.json", "build", &r)
		got, err := p.Build(r)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Files, func(f wire.BuiltFile) bool { return f.Path == builtPath && f.Role == wire.RoleBuilt }) {
			t.Fatalf("no %s among the built files: %+v", builtPath, got.Files)
		}
	})
}
