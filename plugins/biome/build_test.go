package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const rule = "ts.size.1"

func entry(value string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: complexity, Target: "source", Severity: wire.SeverityError, Rules: []string{rule}}, Files: []string{"repository"}, Exempt: []string{}}
	if value != "" {
		e.Value = wire.Value(value)
	}
	return e
}

func request(entries ...wire.BuildEntry) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "2.6.12", VersionFrom: "manifest", Inputs: []wire.File{}, Places: map[string]wire.Value{}, Packages: []wire.BuildPackage{{Tags: []string{}, Entries: append([]wire.BuildEntry{}, entries...)}}, Own: []wire.File{}, LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{}, Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}, StandsAt: ".gragas/presets/biome"}
}

// build is the response and its rules.json.
func build(t *testing.T, req wire.BuildRequest) (wire.BuildResponse, config) {
	t.Helper()
	out, err := Biome{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	var c config
	for _, f := range out.Files {
		if f.Path == configName {
			if err := json.Unmarshal([]byte(f.Text), &c); err != nil {
				t.Fatal(err)
			}
		}
	}
	return out, c
}

// said is what the overrides that start at these includes set the complexity rule to, as "level options".
func said(c config, includes ...string) string {
	for _, o := range c.Overrides {
		if slices.Equal(o.Includes, includes) {
			group, name, _ := strings.Cut(complexity, "/")
			s := o.Linter.Rules[group][name]
			options := strings.NewReplacer(" ", "", "\n", "").Replace(string(s.Options))
			return strings.TrimSpace(s.Level + " " + options)
		}
	}
	return "no override"
}

func want(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOnlyBoundRulesAreOn(t *testing.T) {
	_, c := build(t, request(entry("20")))
	if c.Linter.Rules.Preset != "none" || c.Formatter.Enabled || c.Assist.Enabled {
		t.Errorf("preset %q, formatter %v, assist %v", c.Linter.Rules.Preset, c.Formatter.Enabled, c.Assist.Enabled)
	}
	if len(c.Overrides) != 1 || len(c.Overrides[0].Linter.Rules) != 1 {
		t.Fatalf("overrides %+v", c.Overrides)
	}
	want(t, said(c, "**"), `error {"maxAllowedComplexity":20}`)
}

// A config of Biome's below the root applies under --config-path too, and can turn a rule off. Each of its names is
// taken out with "!!": with "!" Biome still reads it.
func TestNestedConfigsAreNotRead(t *testing.T) {
	_, c := build(t, request(entry("20")))
	want(t, strings.Join(c.Files.Includes, " "), everyFile+" "+presetsOut+" !!**/biome.json !!**/biome.jsonc !!**/.biome.json !!**/.biome.jsonc")
}

func TestATrialAndAWarningAreInfo(t *testing.T) {
	trial, warning := entry("20"), entry("20")
	trial.Trial = true
	warning.Severity = wire.SeverityWarning
	for name, e := range map[string]wire.BuildEntry{"trial": trial, "warning": warning} {
		_, c := build(t, request(e))
		if got := said(c, "**"); got != `info {"maxAllowedComplexity":20}` {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestAProjectsNumberReplacesTheEntrys(t *testing.T) {
	req := request(entry("20"))
	req.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Target: "source", Value: wire.Value("15")}}
	out, c := build(t, req)
	want(t, said(c, "**"), `error {"maxAllowedComplexity":15}`)
	if len(out.NotDone) != 0 {
		t.Errorf("not done %+v", out.NotDone)
	}
}

func TestAProjectsNumberForAFolder(t *testing.T) {
	req := request(entry("20"))
	req.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Value: wire.Value("15"), Folders: []string{"web"}}}
	_, c := build(t, req)
	want(t, said(c, "**"), `error {"maxAllowedComplexity":20}`)
	want(t, said(c, "web/**"), `error {"maxAllowedComplexity":15}`)
}

func TestLeftOutAndLevel(t *testing.T) {
	for _, folders := range [][]string{nil, {"web"}} {
		at := "**"
		if len(folders) > 0 {
			at = "web/**"
		}
		req := request(entry("20"))
		req.LeftOut = []wire.RuleLeftOut{{Rule: rule, Folders: folders}}
		_, c := build(t, req)
		want(t, said(c, at), "off")
		req = request(entry("20"))
		req.Level = []wire.RuleLevel{{Rule: rule, Level: "warn", Folders: folders}}
		_, c = build(t, req)
		want(t, said(c, at), `info {"maxAllowedComplexity":20}`)
	}
}

func TestWhatCannotBeCarriedOutIsTold(t *testing.T) {
	held := entry("20")
	held.Rules = []string{rule, "ts.size.2"}
	for what, change := range map[string]func(*wire.BuildRequest){
		"leave-out":  func(r *wire.BuildRequest) { r.LeftOut = []wire.RuleLeftOut{{Rule: rule}} },
		"level-warn": func(r *wire.BuildRequest) { r.Level = []wire.RuleLevel{{Rule: rule, Level: "warn"}} },
		"change": func(r *wire.BuildRequest) {
			r.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Value: wire.Value(`"low"`)}}
		},
	} {
		req := request(held)
		change(&req)
		out, c := build(t, req)
		want(t, said(c, "**"), `error {"maxAllowedComplexity":20}`)
		if len(out.NotDone) != 1 || out.NotDone[0].What != what || out.NotDone[0].Rule != rule {
			t.Errorf("%s: not done %+v", what, out.NotDone)
		}
	}
}

func TestExemptFilesAreTakenOutOfTheirRule(t *testing.T) {
	e := entry("20")
	e.Exempt = []string{"**/*.test.ts"}
	_, c := build(t, request(e))
	want(t, said(c, "**"), "off")
	want(t, said(c, "**", "!**/*.test.ts"), `error {"maxAllowedComplexity":20}`)
}

func TestWhatIsNoRuleIsRefused(t *testing.T) {
	for name, change := range map[string]func(*wire.BuildEntry){
		"no group":  func(e *wire.BuildEntry) { e.Key, e.Value = "noExcessiveCognitiveComplexity", nil },
		"no number": func(e *wire.BuildEntry) { e.Value = wire.Value("0") },
		"a value elsewhere": func(e *wire.BuildEntry) {
			e.Key = "suspicious/noDebugger"
		},
		"no severity":                func(e *wire.BuildEntry) { e.Severity = "" },
		"options that are no object": func(e *wire.BuildEntry) { e.Options = wire.Value(`[1]`) },
	} {
		e := entry("20")
		change(&e)
		if _, err := (Biome{}).Build(request(e)); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}
