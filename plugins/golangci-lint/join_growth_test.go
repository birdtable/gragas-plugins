package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestJoiningAListGrowsWithItsRows holds the work of a join from half the project's rows to all of them, in
// allocations, not seconds: with each key made once it about doubles, and made anew at every compare it is fourfold.
func TestJoiningAListGrowsWithItsRows(t *testing.T) {
	rows := func(from, n int) *yaml.Node {
		var b strings.Builder
		b.WriteString("forbid:\n")
		for i := from; i < from+n; i++ {
			fmt.Fprintf(&b, "  - pattern: sprocket%05d\n    msg: a made-up part\n", i)
		}
		root, err := document([]byte(b.String()))
		if err != nil {
			t.Fatal(err)
		}
		return child(root, "forbid")
	}
	rulebook := rows(0, 50)
	cost := func(n int) float64 {
		theirs := rows(25, n)
		merged := &yaml.Node{Kind: yaml.SequenceNode}
		got := testing.AllocsPerRun(1, func() {
			join(rulebook, theirs, merged, []string{"linters", "settings", "forbidigo", "forbid"})
		})
		if want := n + 25; len(merged.Content) != want || !slices.Contains(merged.Content, rulebook.Content[0]) {
			t.Fatalf("%d rows joined, want %d with the rulebook's", len(merged.Content), want)
		}
		return got
	}
	if half, whole := cost(200), cost(400); whole > 3*half {
		t.Errorf("twice the rows cost %.1f times the allocations", whole/half)
	}
}
