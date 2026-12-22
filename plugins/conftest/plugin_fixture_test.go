package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A fixture ending .rego in a policy folder, or in any folder below it, is refused: Conftest would load it with the
// policies.
func TestAFixtureThatWouldLoadAsAPolicyIsRefused(t *testing.T) {
	for _, c := range []struct {
		policy  []string
		fixture string
		refused bool
	}{
		{[]string{"policy"}, "policy/extra.rego", true},
		{[]string{"policy"}, "policy/a/b/extra.rego", true},
		{[]string{"policy"}, "Policy/Extra.REGO", true},
		{[]string{"a", "rules/x"}, "rules/x/extra.rego", true},
		{[]string{"rules/one.rego"}, "rules/One.rego", true},
		{[]string{"policy"}, "policy/input.json", false},
		{[]string{"policy"}, "policy-examples/extra.rego", false},
		{[]string{"policy"}, "extra.rego", false},
		{[]string{"rules/x"}, "rules/extra.rego", false},
	} {
		_, err := runPlan(wire.PlanRequest{Fixtures: []string{c.fixture}}, settings{policy: c.policy, namespaces: []string{"main"}})
		if refused := err != nil; refused != c.refused {
			t.Errorf("policy %q, fixture %q: refused is %v, want %v (%v)", c.policy, c.fixture, refused, c.refused, err)
		}
	}
}
