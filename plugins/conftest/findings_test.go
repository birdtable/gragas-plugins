package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// answerOf is one namespace's result for a file, with nothing raised.
func answerOf(name string) string {
	return `{"filename":"` + name + `","namespace":"main","successes":1}`
}

// TestFindingsAreHeldToTheFixtures: a run that does not answer for every file named is not a clean one. Conftest 0.71.1
// prints null where --namespace is a pattern that matches no package.
func TestFindingsAreHeldToTheFixtures(t *testing.T) {
	const one, both = "fix/a.json", "fix/a.json fix/b.json"
	a := answerOf("/scratch/fix/a.json")
	for _, c := range []struct {
		name, fixtures, config string
		exit                   int
		stdout                 string
		ran                    bool
	}{
		{"null", one, "", 0, "null", false},
		{"an empty list", one, "", 0, "[]", false},
		{"one file of two", both, "", 0, "[" + a + "]", false},
		{"another file's result", one, "", 0, "[" + answerOf("/scratch/fix/b.json") + "]", false},
		{"each file", both, "", 0, "[" + a + "," + answerOf("/scratch/fix/b.json") + "]", true},
		{"a file in two namespaces", one, "", 0, "[" + a + "," + a + "]", true},
		{"combined", both, "combine = true\n", 0, "[" + answerOf("Combined") + "]", true},
		{"combined, an empty list", both, "combine = true\n", 0, "[]", false},
		{"combined without the setting", one, "", 0, "[" + answerOf("Combined") + "]", false},
		{"exit 1 with nothing raised", one, "", 1, "[" + a + "]", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			req := wire.FindingsRequest{
				Fixtures: strings.Fields(c.fixtures),
				Gathered: wire.Gathered{Scratch: "/scratch", Have: []wire.Result{{Kind: wire.KindRun, Exit: &c.exit, Stdout: &wire.Bytes{Data: []byte(c.stdout)}}}},
			}
			if c.config != "" {
				req.Config = []wire.Config{{Path: configFile, Data: &wire.Bytes{Data: []byte(c.config)}}}
			}
			got, err := Conftest{}.Findings(req)
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran {
				t.Fatalf("ran %v (%q), want %v", got.Ran, got.Why, c.ran)
			}
		})
	}
}
