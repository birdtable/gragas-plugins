package main

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestRegoRulesReadsThePackageAndTheHeadsInFileOrder(t *testing.T) {
	text := "package main.docker # the policy\n\n" +
		"default deny := false\n" +
		"deny[msg] {\n  msg := \"x\"\n}\n" +
		"warn_latest contains msg if {\n  msg := \"y\"\n}\n" +
		"violation_x := true\n" +
		"deny_fn(a) := a\n" +
		"  deny[inner] {\n"
	pkg, rules := regoRules(text)
	if pkg != "main.docker" {
		t.Errorf("package %q, want main.docker", pkg)
	}
	want := []rule{
		{"deny", wire.SeverityError},
		{"warn_latest", wire.SeverityWarning},
		{"violation_x", wire.SeverityError},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("rules %+v, want %+v", rules, want)
	}
}

func TestAPolicyWithNoPackageOrHeadHasNone(t *testing.T) {
	pkg, rules := regoRules("# nothing\nallow := true\r\n")
	if pkg != "" || len(rules) != 0 {
		t.Errorf("got %q and %+v, want none", pkg, rules)
	}
}

func TestOnlyTheFirstPackageLineCounts(t *testing.T) {
	pkg, _ := regoRules("package a\npackage b\n")
	if pkg != "a" {
		t.Errorf("package %q, want a", pkg)
	}
}

// TestAValueConftestWouldSplitIsRefused: Conftest splits a plain policy or namespace string at a comma, and parses
// each --policy and --namespace the run passes as a line of CSV, so a comma, a quote or a line break would make it check
// other folders or namespaces than the plan reads.
func TestAValueConftestWouldSplitIsRefused(t *testing.T) {
	for _, c := range []struct{ name, toml string }{
		{"a comma in a policy path", `policy = "a,b"`},
		{"a comma in a listed policy path", `policy = ["a,b"]`},
		{"a comma in a namespace", `namespace = "main,extra"`},
		{"a comma in a listed namespace", `namespace = ["main,extra"]`},
		{"a quote in a policy path", `policy = 'pol"icy'`},
		{"a quoted namespace", `namespace = '"main"'`},
		{"a line break in a policy path", `policy = "policy\nextra"`},
		{"a line break in a namespace", `namespace = "main\nextra"`},
		{"a carriage return in a namespace", `namespace = "main\rextra"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := wire.Config{Path: configFile, Data: &wire.Bytes{Data: []byte(c.toml + "\n")}}
			_, err := Conftest{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Config: []wire.Config{cfg}}, For: wire.ForConfig, Target: "config"})
			if err == nil {
				t.Errorf("the plan for %s was made, want a refusal", c.toml)
			}
		})
	}
}

// TestAPolicyPathWithASignIsRefused: Conftest reads a policy path as written, and the read step of a plan reads it as a
// glob, so a sign in one would read a folder Conftest never opens. A colon splits the path into a data prefix and
// another path.
func TestAPolicyPathWithASignIsRefused(t *testing.T) {
	for _, c := range []struct{ name, path string }{
		{"a star", "pol*"},
		{"two stars", "**"},
		{"a question mark", "polic?"},
		{"a colon", "data:policy"},
		{"an open bracket", "p[o]licy"},
		{"a close bracket", "policy]"},
		{"an open brace", "{policy,extra}"},
		{"a close brace", "policy}"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := wire.Config{Path: configFile, Data: &wire.Bytes{Data: []byte("policy = \"" + c.path + "\"\n")}}
			_, err := Conftest{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Config: []wire.Config{cfg}}, For: wire.ForConfig, Target: "config"})
			if err == nil {
				t.Errorf("the plan for policy %q was made, want a refusal", c.path)
			}
		})
	}
}
