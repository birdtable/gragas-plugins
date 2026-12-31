package main

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const ownFile = ".gragas/presets/squawk/" + ownName

// ownBuild is a build of one entry, ban-drop-table, which leaves the other rules out, with the project's own file.
func ownBuild(own ...string) wire.BuildRequest {
	req := buildOf(wire.BuildPackage{Tags: []string{}, Entries: []wire.BuildEntry{built("ban-drop-table", false, "r.1")}})
	for _, text := range own {
		req.Own = append(req.Own, file(ownFile, text))
	}
	return req
}

func builtOf(t *testing.T, req wire.BuildRequest) settings {
	t.Helper()
	res, err := Squawk{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	s, err := readConfig([]wire.Config{conf(builtName, res.Files[0].Text)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// TestBuildTakesTheProjectsOwnLines: a list the project writes is the whole list of the built file, the other one stays,
// and a rule the project turns on is not left excluded.
func TestBuildTakesTheProjectsOwnLines(t *testing.T) {
	plain := builtOf(t, ownBuild())
	if !plain.excluded["ban-char-field"] || plain.excluded["ban-drop-table"] || plain.included["require-table-schema"] {
		t.Fatalf("without own lines: %v %v", plain.included, plain.excluded)
	}
	s := builtOf(t, ownBuild("excluded_rules = [\"ban-drop-database\"]\n"))
	if !s.excluded["ban-drop-database"] || s.excluded["ban-char-field"] {
		t.Errorf("the project's excluded_rules is not the whole list: %v", s.excluded)
	}
	s = builtOf(t, ownBuild("included_rules = [\"require-table-schema\", \"ban-char-field\"]\n"))
	if !s.included["require-table-schema"] || s.excluded["ban-char-field"] || !s.excluded["ban-drop-database"] {
		t.Errorf("the project's included_rules: %v %v", s.included, s.excluded)
	}
}

// TestBuildRefusesOwnLines: the project's file is held to what a config is held to, and it is one.
func TestBuildRefusesOwnLines(t *testing.T) {
	for name, c := range map[string]struct {
		own  []string
		path string
	}{
		"a key":          {[]string{"pg_version = \"9\"\n"}, "/own/0"},
		"excluded paths": {[]string{"excluded_paths = [\"a.sql\"]\n"}, "/own/0"},
		"no rule":        {[]string{"included_rules = [\"nothing\"]\n"}, "/own/0"},
		"two files":      {[]string{"", ""}, "/own/1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Squawk{}.Build(ownBuild(c.own...))
			var refused *wire.Error
			if !errors.As(err, &refused) || refused.Code != wire.CodeRefused || refused.Path != c.path {
				t.Errorf("answered %v, want refused at %s", err, c.path)
			}
		})
	}
}

// TestCompareNamesWhatAnOwnLineWeakens: an excluded rule, and a list of included rules that lacks an asked one, are
// weaker. A config of the project's own that is not merged into ours says nothing by what it lacks.
func TestCompareNamesWhatAnOwnLineWeakens(t *testing.T) {
	packages := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{
		built("ban-drop-table", false, "r.1"), built("require-table-schema", false, "r.2")}}}
	weaker := func(path, text string) []string {
		res, err := Squawk{}.Compare(wire.CompareRequest{Packages: packages, Own: []wire.File{file(path, text)}, Built: []wire.File{}})
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, l := range res.Lines {
			if l.Verdict == wire.VerdictWeaker {
				out = append(out, l.Rule)
			}
		}
		return out
	}
	for text, want := range map[string][]string{
		"excluded_rules = [\"ban-drop-table\"]\n":       {"r.1"},
		"included_rules = [\"ban-char-field\"]\n":       {"r.2"},
		"included_rules = []\n":                         {"r.2"},
		"included_rules = [\"require-table-schema\"]\n": {"none"},
		"excluded_rules = []\n":                         {"none"},
	} {
		got := weaker(ownFile, text)
		if len(got) == 0 {
			got = []string{"none"}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: weaker %v, want %v", text, got, want)
		}
	}
	if got := weaker(".squawk.toml", "included_rules = [\"ban-char-field\"]\n"); len(got) != 0 {
		t.Errorf("a config of the project's own: weaker %v", got)
	}
}

// TestTheOwnFileIsTheManifests: compare knows the merged file by the name the manifest gives it.
func TestTheOwnFileIsTheManifests(t *testing.T) {
	build, _ := manifest(t)["build"].(map[string]any)
	if build["own"] != ownName {
		t.Fatalf("build.own is %v, and compare looks for %q", build["own"], ownName)
	}
}
