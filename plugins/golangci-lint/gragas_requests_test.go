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

// TestGragasOwnRequests: the plugin refuses none of gragas's own requests and answers each for the files it names.
// The rules bound are the rulebook's at bede179c. The recorded built text holds not exactly these rules, so no
// rule-for-rule result is asked for.
func TestGragasOwnRequests(t *testing.T) {
	p, err := newPlugin(adapter)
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
			got, err := p.Entries(r)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Entries) == 0 {
				t.Fatal("no entry of the config")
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
		if !slices.ContainsFunc(got.Files, func(f wire.BuiltFile) bool { return path.Base(f.Path) == mergeFile }) {
			t.Fatalf("no %s among the built files: %+v", mergeFile, got.Files)
		}
	})
	t.Run("compare", func(t *testing.T) {
		var r wire.CompareRequest
		recorded(t, "06-compare.json", "compare", &r)
		got, err := p.Compare(r)
		if err != nil {
			t.Fatal(err)
		}
		// The file sets gocyclo's min-complexity, bound by code.idioms.4, and the entry gives gocyclo no value to compare
		// with: an answer that lists it as unread, "not known", answers for the file as a line does.
		own := r.Own[0].Path
		if !slices.ContainsFunc(got.Lines, func(l wire.CompareLine) bool { return l.File == own }) &&
			!slices.ContainsFunc(got.Unread, func(u wire.Unread) bool { return u.File == own }) {
			t.Fatalf("no word of %s: %+v, unread %+v", own, got.Lines, got.Unread)
		}
	})
}
