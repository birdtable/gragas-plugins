package main

import (
	"fmt"
	"go/version"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// runsAllFrom is the first Go version of run.go under which the tool runs every linter: below it, copyloopvar and
// intrange report nothing. Unset, the tool reads the version of go.mod.
const runsAllFrom = "go1.22"

// newEnough is whether the value of run.go is unset or a Go version from runsAllFrom on. It is read as YAML gives it,
// so 1.30 with no quotes is the number 1.3. A release candidate of 1.22 is under 1.22 to the tool.
func newEnough(n *yaml.Node) bool {
	var v any
	if n.Kind != yaml.ScalarNode || n.Decode(&v) != nil {
		return false
	}
	s := fmt.Sprint(v)
	if f, ok := v.(float64); ok {
		s = strconv.FormatFloat(f, 'f', -1, 64)
	}
	if s == "" {
		return true
	}
	s = "go" + strings.TrimPrefix(s, "go")
	return s == runsAllFrom || version.IsValid(s) && version.Compare(s, runsAllFrom+".0") >= 0
}
