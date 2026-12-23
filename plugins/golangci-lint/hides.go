package main

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

// hides is each key of a run's config by which the report would leave findings out, or name them at another place,
// with no word of it. Only a value that says the tool's own behaviour is taken.
func hides(root *yaml.Node) []string {
	var out []string
	said := func(taken func(*yaml.Node) bool, why string, path ...string) {
		if n := valueAt(root, path); n != nil && n.Tag != "!!null" && !taken(n) {
			out = append(out, strings.Join(path, ".")+" "+why)
		}
	}
	is := func(word string) func(*yaml.Node) bool {
		return func(n *yaml.Node) bool { return n.Tag == "!!bool" && strings.EqualFold(n.Value, word) }
	}
	empty := func(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Value == "" }
	const alone = "reports new code alone: take the key out, and use an exemption in gragas for a finding in old code"
	said(is("false"), alone, "issues", "new")
	for _, key := range []string{"new-from-merge-base", "new-from-patch", "new-from-rev"} {
		said(empty, alone, "issues", key)
	}
	said(is("true"), "false leaves every test file unlinted: take the key out, and use an exemption in gragas for a finding in a test", "run", "tests")
	said(newEnough, "under 1.22, or no Go version, turns copyloopvar and intrange off: take the key out, the tool then reads go.mod (a version that stays is quoted)", "run", "go")
	said(is("false"), "true leaves out every slow linter the config enables: take the key out", "linters", "fast-only")
	said(empty, "names each finding at a file that is not there: take the key out", "output", "path-prefix")
	if movesPaths(root, "") {
		out = append(out, pathModeKey+" other than "+pathMode+" changes which files the exclusions match: take the key out")
	}
	return out
}
