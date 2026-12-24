package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Under go1.22 the tool turns copyloopvar and intrange into linters that report nothing, so a run takes a run.go only
// where it is a Go version from 1.22 on, as YAML gives it: 1.30 with no quotes is the number 1.3.
func TestARunTakesAGoVersionFrom122Alone(t *testing.T) {
	for _, c := range []struct {
		value string
		taken bool
	}{
		{`"1.21"`, false}, {`1.21`, false}, {`1.21.5`, false}, {`go1.21`, false}, {`1`, false}, {`1.30`, false}, {`1.4`, false},
		{`next`, false}, {`true`, false}, {`[1.22]`, false}, {`1.22rc1`, false},
		{`1.22`, true}, {`"1.22.0"`, true}, {`1.26`, true}, {`"1.30"`, true}, {`go1.24.3`, true}, {`""`, true}, {``, true}, {`null`, true},
	} {
		p := newTest(t)
		req := runRequest([]string{"a/bad.go"}, 0)
		req.Config = []wire.Config{cfg(".golangci.yml", "run:\n  go: "+c.value+"\n")}
		_, err := p.Plan(req)
		switch {
		case c.taken && err != nil:
			t.Errorf("go: %s: %v, want a run", c.value, err)
		case !c.taken && (err == nil || !strings.Contains(err.Error(), "run.go")):
			t.Errorf("go: %s: got %v, want a refusal that names run.go", c.value, err)
		}
	}
}
