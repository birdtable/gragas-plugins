package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestOptionsThatSayWhereARuleIsNotHeldDoNotRankAsHeld: a rule the release gives options is ranked against them, and a
// member the read added must not rank as the same or as tighter.
func TestOptionsThatSayWhereARuleIsNotHeldDoNotRankAsHeld(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{notFor, "scope.notJudgedFor"} {
		pair := wire.Pair{Key: "max-lines", Aspect: wire.AspectOptions, Preset: wire.Value(`{"max":300}`),
			Found: wire.Value(`{"max":300,"` + member + `":["src/legacy/"]}`)}
		got, err := Eslint{p}.Rank(wire.RankRequest{ToolVersion: "10.16.0", Pairs: []wire.Pair{pair}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Words) != 1 || got.Words[0] != wire.Unknown {
			t.Errorf("%s: rank = %q, want unknown", member, got.Words)
		}
	}
}
