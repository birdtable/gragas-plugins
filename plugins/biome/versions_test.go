package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnOlderBiomeIsGivenTheRulesItHas: a rule that a later release brought is not written for an older one, which
// would stop the whole run on its name. It is named as not done and as missing, and the other rules still hold.
func TestAnOlderBiomeIsGivenTheRulesItHas(t *testing.T) {
	const later = "nursery/noArrayDelete" // there from 2.6.9
	for version, knows := range map[string]bool{"2.6.7": false, "2.6.8": false, "2.6.9": true, "2.6.12": true} {
		other := entry("")
		other.Key, other.Rules = later, []string{"n"}
		req := request(entry("12"), other)
		req.ToolVersion = version
		built, err := Biome{}.Build(req)
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		config := ""
		for _, f := range built.Files {
			if f.Path == configName {
				config = f.Text
			}
		}
		if got := strings.Contains(config, "noArrayDelete"); got != knows {
			t.Errorf("%s: noArrayDelete written %v, want %v:\n%s", version, got, knows, config)
		}
		if !strings.Contains(config, "noExcessiveCognitiveComplexity") {
			t.Errorf("%s: the rule every release has is gone:\n%s", version, config)
		}
		named := slices.ContainsFunc(built.NotDone, func(n wire.NotDone) bool { return n.Rule == "n" && n.What == "version" })
		if named == knows {
			t.Errorf("%s: not done %+v", version, built.NotDone)
		}
		cmp, err := Biome{}.Compare(wire.CompareRequest{ToolVersion: version, Packages: req.Packages, Built: []wire.File{file(configName, config)}})
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		missing := slices.ContainsFunc(cmp.Missing, func(m wire.MissingRule) bool { return m.Rule == "n" })
		if missing == knows {
			t.Errorf("%s: missing %+v", version, cmp.Missing)
		}
	}
}

// TestABiomeThatDroppedARuleIsNotGivenIt: a rule that a later release took away is not written for it, which would stop
// the whole run on its name, and is named as not done. The releases before it hold it.
func TestABiomeThatDroppedARuleIsNotGivenIt(t *testing.T) {
	const gone = "nursery/noArrayForEach" // there up to 2.6.11
	for version, knows := range map[string]bool{"2.6.7": true, "2.6.11": true, "2.6.12": false} {
		other := entry("")
		other.Key, other.Rules = gone, []string{"n"}
		req := request(entry("12"), other)
		req.ToolVersion = version
		built, err := Biome{}.Build(req)
		if err != nil {
			t.Fatalf("%s: %v", version, err)
		}
		config := ""
		for _, f := range built.Files {
			if f.Path == configName {
				config = f.Text
			}
		}
		if got := strings.Contains(config, "noArrayForEach"); got != knows {
			t.Errorf("%s: noArrayForEach written %v, want %v:\n%s", version, got, knows, config)
		}
		if !strings.Contains(config, "noExcessiveCognitiveComplexity") {
			t.Errorf("%s: the rule every release has is gone:\n%s", version, config)
		}
		i := slices.IndexFunc(built.NotDone, func(n wire.NotDone) bool { return n.Rule == "n" && n.What == "version" })
		if named := i >= 0; named == knows {
			t.Errorf("%s: not done %+v", version, built.NotDone)
		} else if named && !strings.Contains(built.NotDone[i].Why, "went away in 2.6.12") {
			t.Errorf("%s: why %q", version, built.NotDone[i].Why)
		}
	}
}
