package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func planFor(toml string) error {
	cfg := wire.Config{Path: configFile, Data: &wire.Bytes{Data: []byte(toml + "\n")}}
	_, err := Conftest{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Config: []wire.Config{cfg}}, For: wire.ForConfig, Target: "config"})
	return err
}

// TestAKeyThatIsNotServedIsRefused: a key of conftest.toml is served, known to leave the findings as they are, or
// refused by its name.
func TestAKeyThatIsNotServedIsRefused(t *testing.T) {
	for _, c := range []struct{ name, toml, want string }{
		{"a parser", `parser = "yaml"`, "parser"},
		{"a parser, in another case", `PARSER = "yaml"`, "parser"},
		{"a parser, quoted", `"parser" = "yaml"`, "parser"},
		{"an ignore", `ignore = "fix/"`, "ignore"},
		{"fail-on-warn", `fail-on-warn = true`, "fail-on-warn"},
		{"fail-on-warn as text", `fail-on-warn = "false"`, "fail-on-warn"},
		{"capabilities", `capabilities = "caps.json"`, "capabilities"},
		{"proto folders", `proto-file-dirs = ["proto"]`, "proto-file-dirs"},
		{"a key of no flag", `report = "fails"`, "report"},
		{"a config file", `config-file = "other.toml"`, "config-file"},
		{"a table", "[test]\nquiet = true", "test"},
		{"a dotted key", `a.b = 1`, "a"},
		{"a namespace with a star", `namespace = "main*"`, "namespace"},
		{"a namespace with a question mark", `namespace = "mai?"`, "namespace"},
		{"a namespace with a bracket", `namespace = ["main", "[ab]"]`, "namespace"},
		{"a namespace with a backslash", `namespace = 'ma\in'`, "namespace"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := planFor(c.toml); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("the plan for %s: %v; want a refusal that names %s", c.toml, err, c.want)
			}
		})
	}
}

func TestAKeyThatIsServedOrAtItsDefaultPasses(t *testing.T) {
	for _, toml := range []string{
		`parser = ""`, `ignore = ""`, `fail-on-warn = false`, `data = []`, `update = []`, `capabilities = ""`,
		`proto-file-dirs = []`, `namespace = "a.b_c-d"`, `quiet = true`, `no-fail = true`, `output = "table"`,
		`no-color = true`, `suppress-exceptions = true`, `trace = true`, `strict = true`, `rego-version = "v0"`,
		`show-builtin-errors = true`, `junit-hide-message = true`, `github-hide-passed = true`, `tls = false`,
		`stdin-filename = "in"`,
	} {
		t.Run(toml, func(t *testing.T) {
			if err := planFor(toml); err != nil {
				t.Errorf("the plan for %s: %v", toml, err)
			}
		})
	}
}

// TestARunOverAPolicyWithExceptionsIsRefused: the run takes the policy files as read, and holds each to what entries holds
// them to.
func TestARunOverAPolicyWithExceptionsIsRefused(t *testing.T) {
	const deny = "package main\ndeny_root[msg] { msg := 1 }\n"
	const exception = "exception[rules] { rules := [\"root\"] }\n"
	for _, c := range []struct {
		name, toml, policy string
		refused            bool
	}{
		{"an exception rule", "namespace = \"main\"\n", deny + exception, true},
		{"an exception rule, all namespaces", "all-namespaces = true\n", deny + exception, true},
		{"no exception rule", "namespace = \"main\"\n", deny, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := wire.Config{Path: configFile, Data: &wire.Bytes{Data: []byte(c.toml)}}
			_, err := Conftest{}.Plan(wire.PlanRequest{
				Gathered: wire.Gathered{Config: []wire.Config{cfg}, Have: []wire.Result{read(0, 0, file("policy/a.rego", c.policy))}},
				For:      wire.ForRun, Target: "config", Round: 1, Fixtures: []string{"fix/a.json"},
			})
			if c.refused != (err != nil) || err != nil && !strings.Contains(err.Error(), "exceptions") {
				t.Errorf("the run plan: %v; want a refusal %v", err, c.refused)
			}
		})
	}
}

// TestWhatARunAnswers: an answer that holds exceptions did not run; a run that prints nothing did not run; and the
// findings are read whatever the exit code says.
func TestWhatARunAnswers(t *testing.T) {
	const excepted = `[{"filename":"/scratch/fix/a.json","namespace":"main","successes":1,"exceptions":[{"msg":"data.main.exception[_][_] == \"root\""}]}]`
	const failed = `[{"filename":"/scratch/fix/a.json","namespace":"main","successes":0,"failures":[{"msg":"no","metadata":{"query":"data.main.deny_root"}}]}]`
	for _, c := range []struct {
		name, stdout string
		ran          bool
		why          string
		findings     int
	}{
		{"exceptions", excepted, false, "fix/a.json", 0},
		{"nothing printed, as quiet can make it", "", false, "no results", 0},
		{"a failure with exit 0, as no-fail makes it", failed, true, "", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			exit := 0
			got, err := Conftest{}.Findings(wire.FindingsRequest{
				Fixtures: []string{"fix/a.json"},
				Gathered: wire.Gathered{Scratch: "/scratch", Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(c.stdout)}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || !strings.Contains(got.Why, c.why) || len(got.Findings) != c.findings {
				t.Fatalf("ran %v (%q) with %d findings; want %v, %q and %d", got.Ran, got.Why, len(got.Findings), c.ran, c.why, c.findings)
			}
			if c.findings > 0 && got.Findings[0].Severity != wire.SeverityError {
				t.Errorf("severity %v, want error", got.Findings[0].Severity)
			}
		})
	}
}
