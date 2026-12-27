package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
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

// TestGragasOwnRequests: the plugin refuses none of gragas's own requests and answers each for the files it names.
// No result rule for rule is asked beyond the one line of the project's file that the request itself loosens.
// The rules bound are the rulebook's at bede179c.
func TestGragasOwnRequests(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"01-plan.json", "03-plan.json"} {
		t.Run(name, func(t *testing.T) {
			var r wire.PlanRequest
			recorded(t, name, "plan", &r)
			if _, err := p.Plan(r); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, name := range []string{"02-entries.json", "04-entries.json"} {
		t.Run(name, func(t *testing.T) {
			var r wire.EntriesRequest
			recorded(t, name, "entries", &r)
			// The entries come from a run of the tool, and a recorded request holds none (have is empty): the answer
			// is that it is unreadable there, not that the config is refused.
			if _, err := p.Entries(r); err == nil || !strings.Contains(err.Error(), "no run of markdownlint-cli2") {
				t.Fatal(err)
			}
		})
	}
	t.Run("build", func(t *testing.T) {
		var r wire.BuildRequest
		recorded(t, "05-build.json", "build", &r)
		got, err := p.Build(r)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Files, func(f wire.BuiltFile) bool { return path.Base(f.Path) == "shared.markdownlint.jsonc" }) {
			t.Fatalf("no shared.markdownlint.jsonc among the built files: %+v", got.Files)
		}
	})
	t.Run("compare", func(t *testing.T) {
		var r wire.CompareRequest
		recorded(t, "06-compare.json", "compare", &r)
		got, err := p.Compare(r)
		if err != nil {
			t.Fatal(err)
		}
		own := r.Own[0].Path
		if !slices.ContainsFunc(got.Lines, func(l wire.CompareLine) bool { return l.File == own }) {
			t.Fatalf("no line of %s: %+v, unread %+v", own, got.Lines, got.Unread)
		}
	})
}
