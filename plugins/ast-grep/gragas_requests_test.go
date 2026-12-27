package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"slices"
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

// TestGragasOwnRequests: the plugin refuses none of gragas's own requests. The rules bound are the rulebook's at
// bede179c. The recorded built text and entries do not
// agree line for line, so no rule-for-rule result is asked of compare: only that it reads the built file and the
// project's own file.
func TestGragasOwnRequests(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01-plan.json", "03-plan.json", "05-plan.json", "07-plan.json"} {
		t.Run(name, func(t *testing.T) {
			var r wire.PlanRequest
			recorded(t, name, "plan", &r)
			if _, err := p.Plan(r); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, name := range []string{"02-entries.json", "04-entries.json", "06-entries.json", "08-entries.json"} {
		t.Run(name, func(t *testing.T) {
			var r wire.EntriesRequest
			recorded(t, name, "entries", &r)
			got, err := p.Entries(r)
			if err != nil {
				t.Fatal(err)
			}
			// An empty rules file, as 04 sends one, has no entry to give.
			if empty := len(r.Config[0].Data.Raw()) == 0; empty != (len(got.Entries) == 0) {
				t.Fatalf("entries of the config: %+v", got.Entries)
			}
		})
	}
	t.Run("build", func(t *testing.T) {
		var r wire.BuildRequest
		recorded(t, "09-build.json", "build", &r)
		got, err := p.Build(r)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Files, func(f wire.BuiltFile) bool { return path.Base(f.Path) == "rules.yml" }) {
			t.Fatalf("no rules.yml among the built files: %+v", got.Files)
		}
	})
	t.Run("compare", func(t *testing.T) {
		var r wire.CompareRequest
		recorded(t, "10-compare.json", "compare", &r)
		got, err := p.Compare(r)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Unread) != 0 {
			t.Fatalf("not read: %+v", got.Unread)
		}
		t.Logf("lines %+v, missing %+v", got.Lines, got.Missing)
	})
}
