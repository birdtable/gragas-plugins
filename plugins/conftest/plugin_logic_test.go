package main

import (
	"maps"
	"reflect"
	"slices"
	"strings"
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

// entriesOf asks Entries over the policy files, a config naming namespaces where toml is not empty.
func entriesOf(t *testing.T, toml string, files map[string]string) ([]string, error) {
	t.Helper()
	req := wire.EntriesRequest{Target: "config"}
	if toml != "" {
		req.Config = []wire.Config{{Path: configFile, Data: &wire.Bytes{Data: []byte(toml)}}}
	}
	read := wire.Result{Kind: wire.KindRead}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		text := files[name]
		read.Files = append(read.Files, wire.File{Path: name, Data: wire.Bytes{Data: []byte(text)}})
	}
	req.Have = []wire.Result{read}
	got, err := Conftest{}.Entries(req)
	keys := []string{}
	for _, e := range got.Entries {
		keys = append(keys, e.Key)
	}
	slices.Sort(keys)
	return keys, err
}

// TestAPolicyWithExceptionsIsNotRead: a rule an exception names never fires, so
// the policy is refused, naming the file and the line.
func TestAPolicyWithExceptionsIsNotRead(t *testing.T) {
	const deny = "package main\ndeny_root[msg] { msg := 1 }\n"
	for name, c := range map[string]struct {
		toml  string
		files map[string]string
		want  string
	}{
		"exception[rules]":        {files: map[string]string{"policy/a.rego": deny + "exception[rules] { rules := [\"root\"] }\n"}, want: "policy/a.rego line 3"},
		"exception contains":      {files: map[string]string{"policy/a.rego": deny, "policy/b.rego": "package main\nexception contains rules if { rules := [\"root\"] }\n"}, want: "policy/b.rego line 2"},
		"indented":                {files: map[string]string{"policy/a.rego": deny + "  exception[r] { r := [\"root\"] }\n"}, want: "line 3"},
		"after a raw string":      {files: map[string]string{"policy/a.rego": "package main\nx := `a\nb`\nexception[r] { r := [x] }\n"}, want: "line 4"},
		"a test file":             {files: map[string]string{"policy/a.rego": deny, "policy/a_test.rego": "package main\nexception[r] { r := [\"root\"] }\n"}, want: "policy/a_test.rego line 2"},
		"a package above":         {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nb.exception[r] { r := [\"root\"] }\n"}, want: "line 2: a rule that reaches into the package below, a.b"},
		"above, a string":         {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nb[\"exception\"][r] { r := [\"root\"] }\n"}, want: "line 2: a rule that reaches"},
		"above, backticks":        {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nb[`exception`][r] { r := [\"root\"] }\n"}, want: "line 2: a rule that reaches"},
		"above, after an if":      {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nx if true b[\"exception\"] contains [\"root\"] if true\n"}, want: "line 2: a rule that reaches"},
		"above, after a contains": {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\ns contains 1 b[\"exception\"] contains [\"root\"]\n"}, want: "line 2: a rule that reaches"},
		"above, a variable":       {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nb[k] contains r if { k := \"exception\"; r := [\"root\"] }\n"}, want: "line 2: a rule that reaches"},
		"above, a deny":           {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nb.deny_x contains m if { m := 1 }\n"}, want: "line 2: a rule that reaches"},
		"above, a default":        {toml: "namespace = \"a.b.c\"\n", files: map[string]string{"policy/a.rego": "package a\nx := 1\ndefault b.c = 1\n"}, want: "line 3: a rule that reaches"},
		"above, on one line":      {toml: "namespace = \"a.b\"\n", files: map[string]string{"policy/a.rego": "package a\nx { true } b.y { true }\n"}, want: "line 2: a rule that reaches"},
		"above, all": {toml: "all-namespaces = true\n", files: map[string]string{"policy/a.rego": "package a\nb[\"exception\"][r] { r := [\"root\"] }\n",
			"policy/b.rego": "package a.b\ndeny_root[msg] { msg := 1 }\n"}, want: "policy/a.rego line 2"},
		"a package below":     {files: map[string]string{"policy/a.rego": "package main.exception\nx := 1\n"}, want: "main.exception"},
		"two packages below":  {files: map[string]string{"policy/a.rego": "package main.exception.x\nx := 1\n"}, want: "main.exception.x"},
		"all namespaces":      {toml: "all-namespaces = true\n", files: map[string]string{"policy/a.rego": "package k.exception\nx := 1\n"}, want: "k.exception"},
		"a bracketed package": {files: map[string]string{"policy/a.rego": "package main[\"exception\"]\nx := 1\n"}, want: "package line"},
		"no end to a string":  {files: map[string]string{"policy/a.rego": deny + "x := `a\n"}, want: "line 3: a string does not end"},
		"a line's string":     {files: map[string]string{"policy/a.rego": deny + "x := \"a\ny := 1\n"}, want: "line 3: a string does not end"},
		"a template string":   {files: map[string]string{"policy/a.rego": deny + "x := $\"{1}\"\n"}, want: "line 3: a template string"},
	} {
		t.Run(name, func(t *testing.T) {
			keys, err := entriesOf(t, c.toml, c.files)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("entries %v, %v; want a refusal holding %q", keys, err, c.want)
			}
		})
	}
}

// TestWhatACommentOrAStringHoldsIsNotCode: the word in one is read past, a rule
// head in a raw string is no rule, and a regex in backticks is read.
func TestWhatACommentOrAStringHoldsIsNotCode(t *testing.T) {
	for name, c := range map[string]struct {
		text string
		want []string
	}{
		"the word in a comment":    {"# no exception here\npackage main # exception\ndeny_a[m] { m := 1 }\n", []string{"main.deny_a"}},
		"the word in a string":     {"package main\ndeny_a[m] { m := \"an \\\"exception\\\" # here\" }\ndeny_b[m] { m := 1 }\n", []string{"main.deny_a", "main.deny_b"}},
		"a head in a raw string":   {"package main\nx := `\ndeny_no[m] {\nexception\n`\ndeny_a[m] { m := x }\n", []string{"main.deny_a"}},
		"a regex":                  {"package main\ndeny_a[m] { regex.match(`^\\s*\"#$`, input.x); m := 1 }\nwarn_b[m] { m := 1 }\n", []string{"main.deny_a", "main.warn_b"}},
		"the word in a longer one": {"package main\ndeny_exception_list[m] { m := 1 }\n", []string{"main.deny_exception_list"}},
		"another namespace":        {"package other\nexception[r] { r := [\"a\"] }\n", []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			keys, err := entriesOf(t, "", map[string]string{"policy/a.rego": c.text})
			if err != nil || !slices.Equal(keys, c.want) {
				t.Errorf("entries %v, %v; want %v", keys, err, c.want)
			}
		})
	}
}

// TestAPackageAboveThatStaysInItsOwnIsRead: the next part of a namespace's
// name in a body or a value is no head, and the word in a rule of the package
// above is not the namespace's exception.
func TestAPackageAboveThatStaysInItsOwnIsRead(t *testing.T) {
	above := "package a\nexception[r] { r := [\"x\"] }\nbb := 1\nhelper(x) = y {\n  b := x\n  y := b\n}\nz := {\n  b.c\n}\n"
	keys, err := entriesOf(t, "namespace = \"a.b\"\n", map[string]string{"policy/a.rego": above, "policy/b.rego": "package a.b\ndeny_root[msg] { msg := 1 }\n"})
	if err != nil || !slices.Equal(keys, []string{"a.b.deny_root"}) {
		t.Errorf("entries %v, %v; want a.b.deny_root", keys, err)
	}
}

// TestThePackageLineIsNoRuleOfThePackageBelow: a namespace a.a makes the name
// on the line "package a" the part that is looked for.
func TestThePackageLineIsNoRuleOfThePackageBelow(t *testing.T) {
	keys, err := entriesOf(t, "namespace = \"a.a\"\n", map[string]string{"policy/a.rego": "# a\npackage a\nx := 1\n", "policy/b.rego": "package a.a\ndeny_root[msg] { msg := 1 }\n"})
	if err != nil || !slices.Equal(keys, []string{"a.a.deny_root"}) {
		t.Errorf("entries %v, %v; want a.a.deny_root", keys, err)
	}
}

// TestEveryHeadAfterAnythingIsRefused crosses each form of a head that reaches
// into the package below with each thing that can stand before it.
func TestEveryHeadAfterAnythingIsRefused(t *testing.T) {
	heads := map[string]string{
		"dot":       `b.exception[r] { r := ["root"] }`,
		"string":    `b["exception"][r] { r := ["root"] }`,
		"backticks": "b[`exception`][r] { r := [\"root\"] }",
		"variable":  `b[k] contains r if { k := "exception"; r := ["root"] }`,
		"default":   `default b.c = 1`,
		"contains":  `b.exception contains ["root"] if true`,
		"second":    `s contains 1 b["exception"] contains ["root"]`,
	}
	before := map[string]string{
		"a line start":             "",
		"a closing brace":          "x { true } ",
		"a closing parenthesis":    "x := f(1) ",
		"a name ending in package": "x := mypackage\n",
		"a ref ending in .package": "x := input.package\n",
		"a name":                   "x := y\n",
		"a number":                 "x := 1\n",
		"a string":                 "x := \"package\"\n",
		"a comment line":           "# package\n",
		"true":                     "x if true ",
	}
	for hk, head := range heads {
		for bk, b := range before {
			_, err := entriesOf(t, "namespace = \"a.b\"\n", map[string]string{"policy/a.rego": "package a\n" + b + head + "\n"})
			if err == nil || !strings.Contains(err.Error(), "a rule that reaches") {
				t.Errorf("%s after %s: %v; want a refusal", hk, bk, err)
			}
		}
	}
}
