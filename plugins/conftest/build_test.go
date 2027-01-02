package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const good = "package gragas.pinned\n\nimport rego.v1\n\ndeny contains msg if {\n\tinput.image == \"latest\"\n\tmsg := \"pin it\"\n}\n"

func ruled(key string, options any, rules ...string) wire.BuildEntry {
	text, _ := json.Marshal(options)
	return wire.BuildEntry{Files: []string{"**/*.yml"}, PresetEntry: wire.PresetEntry{Key: key, Target: "config", Severity: wire.SeverityError,
		Options: wire.Value(text), Rules: rules}}
}

func buildOf(req wire.BuildRequest, entries ...wire.BuildEntry) (wire.BuildResponse, error) {
	req.Packages = []wire.BuildPackage{{Entries: entries}}
	return Conftest{}.Build(req)
}

func atWarning(e wire.BuildEntry) wire.BuildEntry {
	e.Severity = wire.SeverityWarning
	return e
}

func paths(files []wire.BuiltFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestBuildWritesOnePolicyFileAnEntry(t *testing.T) {
	entry := ruled("pinned", map[string]any{"rego": strings.TrimSuffix(good, "\n")}, "r.1")
	got, err := buildOf(wire.BuildRequest{}, entry, entry)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths(got.Files), []string{"pinned.rego", "c.toml", "caps.json", "run.sh"}) || len(got.Lines) != 0 {
		t.Fatalf("files = %v, lines = %+v", paths(got.Files), got.Lines)
	}
	if got.Files[0].Text != `# gragas-run: {"severity":"error","added":true}`+"\n"+good || got.Files[1].Text != "" || strings.TrimSuffix(got.Files[2].Text, "\n") != strings.TrimSuffix(string(capabilities), "\n") {
		t.Errorf("files = %+v", got.Files[:2])
	}
	got, err = buildOf(wire.BuildRequest{Mark: `made <by> "x"`}, entry)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Files {
		if first, _, _ := strings.Cut(f.Text, "\n"); !strings.Contains(first, "made <by>") {
			t.Errorf("%s: no mark on the first line: %.60q", f.Path, first)
		}
	}
	var read map[string]any
	if err := json.Unmarshal([]byte(got.Files[2].Text), &read); err != nil || read["builtins"] == nil || read["allow_net"] == nil {
		t.Errorf("the marked capabilities are not the list: %v", err)
	}
}

func TestBuildLeavesOutWhatTheProjectDecided(t *testing.T) {
	entry := ruled("pinned", map[string]any{"rego": good}, "r.1")
	for name, req := range map[string]wire.BuildRequest{
		"left out": {LeftOut: []wire.RuleLeftOut{{Rule: "r.1"}}},
		"report":   {Level: []wire.RuleLevel{{Rule: "r.1", Level: wire.SetReport}}},
	} {
		got, err := buildOf(req, entry)
		if err != nil || !slices.Equal(paths(got.Files), []string{shownName}) || len(got.Lines) != 0 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	got, err := buildOf(wire.BuildRequest{LeftOut: []wire.RuleLeftOut{{Rule: "r.1", Folders: []string{"a"}}}}, entry)
	if err != nil || !slices.Equal(paths(got.Files), []string{"pinned.rego", "c.toml", "caps.json", "run.sh"}) || len(got.NotDone) != 1 {
		t.Errorf("left out of a folder: %+v, %v", got, err)
	}
	// A deny ends the gate red whatever level the project sets, so the level is said as not done.
	got, err = buildOf(wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "r.1", Level: wire.SetWarn}}}, entry)
	if err != nil || len(got.NotDone) != 1 || got.NotDone[0].What != "level-warn" ||
		!strings.HasPrefix(got.Files[0].Text, `# gragas-run: {"severity":"error"}`) {
		t.Errorf("set to warn: %+v, %v", got.NotDone, err)
	}
	warning := atWarning(ruled("pinned", map[string]any{"rego": strings.Replace(good, "deny contains", "warn contains", 1)}, "r.1"))
	got, err = buildOf(wire.BuildRequest{Level: []wire.RuleLevel{{Rule: "r.1", Level: wire.SetWarn}}}, warning)
	if err != nil || len(got.NotDone) != 0 || !strings.HasPrefix(got.Files[0].Text, `# gragas-run: {"severity":"warning"}`) {
		t.Errorf("a warn policy set to warn: %+v, %v", got.NotDone, err)
	}
}

// TestTheScriptHoldsTheMarkAndThePolicyNamesAlone: a rule's text, its name and a project's folders stand nowhere in it.
func TestTheScriptHoldsTheMarkAndThePolicyNamesAlone(t *testing.T) {
	other := ruled("also", policy{Rego: strings.Replace(good, "gragas.pinned", "gragas.also", 1)}, "r.$(x)")
	got, err := buildOf(wire.BuildRequest{Mark: "made by us", LeftOut: []wire.RuleLeftOut{{Rule: "r.1", Folders: []string{"$(y)"}}}}, ruled("pinned", policy{Rego: good}, "r.1"), other)
	if err != nil {
		t.Fatal(err)
	}
	list := "git -c core.quotePath=false ls-files --"
	want := "# made by us\nset -euf\nnames=$(" + list + " ':(glob)**/*.yml')\n" +
		"[ -n \"$(" + list + " ':(glob)**/*.yml')\" ] || echo 'conftest: no file git tracks is one of the policy also' >&2\n" +
		"[ -n \"$(" + list + " ':(glob)**/*.yml')\" ] || echo 'conftest: no file git tracks is one of the policy pinned' >&2\n" +
		scriptHead + "exec conftest test --config-file .gragas/presets/conftest/c.toml --capabilities .gragas/presets/conftest/caps.json" +
		" --policy .gragas/presets/conftest/also.rego --policy .gragas/presets/conftest/pinned.rego" +
		" --parser= --combine --all-namespaces --show-builtin-errors --no-fail=false --ignore= --data= --update= -- \"$@\"\n"
	last := got.Files[len(got.Files)-1]
	if last.Path != "run.sh" || last.Text != want {
		t.Errorf("%s:\n%s", last.Path, last.Text)
	}
	for _, mark := range []string{"a\nrm x", "a\rb"} {
		if _, err := buildOf(wire.BuildRequest{Mark: mark}, ruled("pinned", policy{Rego: good}, "r.1")); err == nil || !strings.Contains(err.Error(), "one line") {
			t.Errorf("mark %q: %v", mark, err)
		}
	}
}

func TestBuildNamesARuleOnTrialThatStillDenies(t *testing.T) {
	entry := ruled("pinned", policy{Rego: good}, "r.1")
	entry.Trial = true
	got, err := buildOf(wire.BuildRequest{}, entry)
	if err != nil || len(got.NotDone) != 1 || got.NotDone[0].Rule != "r.1" || got.NotDone[0].What != "level" {
		t.Errorf("%+v, %v", got.NotDone, err)
	}
}

// TestBuildNamesWhatAnEntryNarrows: a policy judges every file of the run, so exempt and a package's folder are said as
// not done.
func TestBuildNamesWhatAnEntryNarrows(t *testing.T) {
	entry := ruled("pinned", policy{Rego: good}, "r.1")
	exempt := entry
	exempt.Exempt = []string{"b/*"}
	web := func(e wire.BuildEntry) wire.BuildPackage {
		return wire.BuildPackage{Folder: "web", Entries: []wire.BuildEntry{e}}
	}
	for name, c := range map[string]struct {
		packages []wire.BuildPackage
		want     string
	}{
		"nothing":                 {[]wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}, web(entry)}, ""},
		"exempt":                  {[]wire.BuildPackage{{Entries: []wire.BuildEntry{exempt}}}, "r.1 exempt []"},
		"exempt in a package":     {[]wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}, web(exempt)}, "r.1 exempt [web]"},
		"one package's own entry": {[]wire.BuildPackage{web(entry)}, "r.1 entry [web]"},
	} {
		got, err := Conftest{}.Build(wire.BuildRequest{Packages: c.packages})
		said := []string{}
		for _, n := range got.NotDone {
			said = append(said, fmt.Sprintf("%s %s %v", n.Rule, n.What, n.Folders))
		}
		if err != nil || strings.Join(said, "; ") != c.want {
			t.Errorf("%s: %q, %v, want %q", name, said, err, c.want)
		}
	}
}

func TestBuildRefusesAPatternThatCouldNameMore(t *testing.T) {
	for _, p := range []string{"", "/a.yml", ".", "a/./b.yml", "../a.yml", "a//b.yml", "a/", "a'b", "a b", "a\nb", "$a", ":(top)a", "!a", "a?", "[a]", "{a,b}"} {
		e := ruled("pinned", policy{Rego: good}, "r.1")
		e.Files = []string{"ok/*.yml", p}
		if _, err := buildOf(wire.BuildRequest{}, e); err == nil || !strings.Contains(err.Error(), "pattern") {
			t.Errorf("%q: %v", p, err)
		}
	}
	e := ruled("pinned", policy{Rego: good}, "r.1")
	e.Files = nil
	if _, err := buildOf(wire.BuildRequest{}, e); err == nil || !strings.Contains(err.Error(), "names no files") {
		t.Errorf("no files: %v", err)
	}
}

func TestAPackagesPatternsAreHeldToItsFolder(t *testing.T) {
	e := ruled("pinned", policy{Rego: good}, "r.1")
	e.Files = []string{"**/a.yml", "web/b.yml", "other/c.yml"}
	build := func(folder string) (wire.BuildResponse, error) {
		return Conftest{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Folder: folder, Entries: []wire.BuildEntry{e}}}})
	}
	out, err := build("web")
	if err != nil {
		t.Fatal(err)
	}
	if want := "':(glob)other/c.yml' ':(glob)web/**/a.yml' ':(glob)web/b.yml'"; !strings.Contains(out.Files[len(out.Files)-1].Text, want) {
		t.Errorf("no %s in %s", want, out.Files[len(out.Files)-1].Text)
	}
	if !slices.ContainsFunc(out.NotDone, func(n wire.NotDone) bool { return n.What == "files" && strings.Contains(n.Why, "other/c.yml") }) {
		t.Errorf("%+v", out.NotDone)
	}
	// The folder is a project's own word and stands in the script.
	if _, err := build("we b"); err == nil || !strings.Contains(err.Error(), "pattern") {
		t.Errorf("a folder with a space: %v", err)
	}
}

func TestBuildRefusesAPolicyThatWouldPassInSilence(t *testing.T) {
	text := func(rego string) wire.BuildEntry { return ruled("pinned", policy{Rego: rego}, "r.1") }
	for name, c := range map[string]struct {
		entries []wire.BuildEntry
		why     string
	}{
		"a name with a dot":        {[]wire.BuildEntry{ruled("a.b", policy{Rego: good}, "r.1")}, "lower-case"},
		"a name in two cases":      {[]wire.BuildEntry{ruled("Pinned", policy{Rego: good}, "r.1")}, "lower-case"},
		"no text":                  {[]wire.BuildEntry{ruled("pinned", policy{}, "r.1")}, "needs its options"},
		"an unknown option":        {[]wire.BuildEntry{ruled("pinned", map[string]any{"rego": good, "parser": "yaml"}, "r.1")}, "needs its options"},
		"another package":          {[]wire.BuildEntry{text(strings.Replace(good, "gragas.pinned", "main", 1))}, "package gragas.pinned"},
		"an exception":             {[]wire.BuildEntry{text(good + "\nexception contains rules if {\n\trules := [\"\"]\n}\n")}, "exceptions"},
		"no rule conftest runs":    {[]wire.BuildEntry{text(strings.Replace(good, "deny contains", "forbid contains", 1))}, "check nothing"},
		"a warn rule at error":     {[]wire.BuildEntry{text(good + "warn contains \"w\" if input.x\n")}, "warn rule"},
		"a deny rule at warn":      {[]wire.BuildEntry{atWarning(text(good))}, "deny rule"},
		"an indented warn":         {[]wire.BuildEntry{text(good + "  warn contains \"w\" if input.x\n")}, "warn rule"},
		"a warn after a semicolon": {[]wire.BuildEntry{text(good + "a := 1; warn contains \"w\" if input.x\n")}, "warn rule"},
		"a warn after a brace":     {[]wire.BuildEntry{text(good + "a if { true } warn_x contains \"w\" if input.x\n")}, "warn rule"},
		"a default warn":           {[]wire.BuildEntry{text(good + "default warn := false\n")}, "warn rule"},
		"an indented deny at warn": {[]wire.BuildEntry{atWarning(text(strings.Replace(good, "deny contains", "warn contains", 1) + "  violation_x contains \"d\" if input.x\n"))}, "deny rule"},
		"two texts for a name":     {[]wire.BuildEntry{text(good), text(good + "# more\n")}, "two texts"},
	} {
		_, err := buildOf(wire.BuildRequest{}, c.entries...)
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %v, want %q", name, err, c.why)
		}
	}
}
