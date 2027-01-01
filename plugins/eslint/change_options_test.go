package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAChangeTakesTheOptionsPlaceWhereThereIsNoValue: as gragas puts it, so that the number a project sets is the one
// ESLint reads. Where there is a value, the change is the value.
func TestAChangeTakesTheOptionsPlaceWhereThereIsNoValue(t *testing.T) {
	for name, c := range map[string]struct {
		key, value, options, change, want string
	}{
		"options alone":            {"max-lines", "", `{"max":1000}`, "300", `"max-lines":["error",300]`},
		"options alone, an object": {"max-params", "", `{"max":4}`, `{"max":3}`, `"max-params":["error",{"max":3}]`},
		"a value":                  {"complexity", "10", "", "5", `"complexity":["error",5]`},
	} {
		entry := ofPackage(c.key, nil, nil, []string{"r"})
		if c.value != "" {
			entry.Value = wire.Value(c.value)
		}
		if c.options != "" {
			entry.Options = wire.Value(c.options)
		}
		got, err := built(t).Build(wire.BuildRequest{
			ToolVersion: "10.16.0", Packages: []packageEntries{{Entries: []packageEntry{entry}}},
			Changed: []changedValue{{Rule: "r", Key: c.key, Target: "source", Value: wire.Value(c.change)}},
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// the object of the change stands after the rulebook's, so it is the one in effect
		said := strings.NewReplacer(" ", "", "\n", "").Replace(got.Files[0].Text)
		last := said[strings.LastIndex(said, `"`+c.key+`":`):]
		if !strings.HasPrefix(last, c.want) {
			t.Errorf("%s: %s, want %s", name, last, c.want)
		}
	}
}

// TestAChangeLeavesAValueBesideOptionsRefused: such a binding was never built, and a change of it is not either.
func TestAChangeLeavesAValueBesideOptionsRefused(t *testing.T) {
	entry := ofPackage("max-lines", wire.Value("1000"), nil, []string{"r"})
	entry.Options = wire.Value(`{"skipComments":true}`)
	req := wire.BuildRequest{ToolVersion: "10.16.0", Packages: []packageEntries{{Entries: []packageEntry{entry}}}}
	_, before := built(t).Build(req)
	req.Changed = []changedValue{{Rule: "r", Key: "max-lines", Target: "source", Value: wire.Value("300")}}
	_, after := built(t).Build(req)
	if before == nil || after == nil || !strings.Contains(after.Error(), "has a value and options") {
		t.Errorf("unchanged %v, changed %v, want both refused", before, after)
	}
}
