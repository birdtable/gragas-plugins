package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// written are the includes of each override that sets the complexity rule to anything but off, with what it sets.
func written(c config) string {
	var out []string
	group, name, _ := strings.Cut(complexity, "/")
	for _, o := range c.Overrides {
		if s := o.Linter.Rules[group][name]; s.Level != off && s.Level != "" {
			out = append(out, strings.Join(o.Includes, " ")+" "+said(config{Overrides: []override{o}}, o.Includes...))
		}
	}
	return strings.Join(out, "; ")
}

// An entry's globs are from the repository's root, for a package below it too.
func TestAnEntrysGlobsAreFromTheRoot(t *testing.T) {
	const at20 = ` error {"maxAllowedComplexity":20}`
	for name, c := range map[string]struct {
		folder        string
		files, exempt []string
		want          string
	}{
		"below its folder":          {"web", []string{"web/src/**"}, nil, "web/src/**" + at20},
		"an exempt below":           {"web", nil, []string{"web/gen/**"}, "web/** !web/gen/**" + at20},
		"any depth":                 {"web", []string{"**/*.ts"}, nil, "web/**/*.ts web/**/*.ts/*" + at20},
		"above its folder":          {"web/src", []string{"web/**/*.ts"}, nil, "web/src/**/*.ts web/src/**/*.ts/*" + at20},
		"a star for a folder":       {"packages/a", []string{"packages/*/src/**"}, nil, "packages/a/src/**" + at20},
		"elsewhere":                 {"web", []string{"api/src/**"}, nil, ""},
		"a folder that is a glob":   {"app/[id]", []string{"repository"}, []string{"gen/**"}, `app/\[id\]/** !gen/**` + at20},
		"a folder with parentheses": {"app/(a)", []string{"**/*.ts"}, nil, "app/(a)/**/*.ts app/(a)/**/*.ts/*" + at20},
	} {
		e := entry("20")
		if c.files != nil {
			e.Files = c.files
		}
		e.Exempt = append([]string{}, c.exempt...)
		req := request()
		req.Packages = append(req.Packages, wire.BuildPackage{Folder: c.folder, Tags: []string{}, Entries: []wire.BuildEntry{e}})
		out, built := build(t, req)
		if got := written(built); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if len(out.NotDone) != 0 {
			t.Errorf("%s: not done %v", name, out.NotDone)
		}
	}
}

// A glob whose reach cannot be told checks every file of the folder, and is told.
func TestAGlobThatCannotBeToldChecksMore(t *testing.T) {
	for _, glob := range []string{"packages/s*/src/**", "**/sdk/**", "packages/sdk", "**/sdk"} {
		e := entry("20")
		e.Files = []string{glob}
		req := request()
		req.Packages = append(req.Packages, wire.BuildPackage{Folder: "packages/sdk", Tags: []string{}, Entries: []wire.BuildEntry{e}})
		out, c := build(t, req)
		want(t, written(c), `packages/sdk/** error {"maxAllowedComplexity":20}`)
		want(t, fmt.Sprint(len(out.NotDone)), "1")
		if len(out.NotDone) == 1 {
			want(t, out.NotDone[0].Rule+" "+out.NotDone[0].What+" "+strings.Join(out.NotDone[0].Folders, " "), rule+" files packages/sdk")
		}
	}
}

// A decision for one folder is written over no file outside it.
func TestADecisionForAFolderStaysInIt(t *testing.T) {
	const root = `** !gen/** error {"maxAllowedComplexity":20}`
	for name, c := range map[string]struct {
		decide func(*wire.BuildRequest)
		want   string
	}{
		"left out": {func(r *wire.BuildRequest) {
			r.LeftOut = []wire.RuleLeftOut{{Rule: rule, Folders: []string{"web"}}}
		}, root},
		"a number": {func(r *wire.BuildRequest) {
			r.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Value: wire.Value("40"), Folders: []string{"web"}}}
		}, root + `; web/** !gen/** error {"maxAllowedComplexity":40}`},
		"a level": {func(r *wire.BuildRequest) {
			r.Level = []wire.RuleLevel{{Rule: rule, Level: "warn", Folders: []string{"web"}}}
		}, root + `; web/** !gen/** info {"maxAllowedComplexity":20}`},
	} {
		e := entry("20")
		e.Exempt = []string{"gen/**"}
		req := request(e)
		c.decide(&req)
		_, built := build(t, req)
		if got := written(built); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// An entry whose glob could not be told checks the whole folder, and does not stand over one whose glob could.
func TestAnUntoldGlobStandsUnderTheOthers(t *testing.T) {
	sure, unsure := entry("20"), entry("20")
	sure.Files = []string{"packages/sdk/src/**"}
	unsure.Files, unsure.Severity = []string{"packages/s*/src/**"}, wire.SeverityWarning
	req := request()
	req.Packages = append(req.Packages, wire.BuildPackage{Folder: "packages/sdk", Tags: []string{}, Entries: []wire.BuildEntry{sure, unsure}})
	_, c := build(t, req)
	want(t, written(c), `packages/sdk/** info {"maxAllowedComplexity":20}; packages/sdk/src/** error {"maxAllowedComplexity":20}`)
}
