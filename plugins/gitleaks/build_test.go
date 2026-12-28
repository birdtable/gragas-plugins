package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key string, off bool, rules ...string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Off: off, Rules: rules}, Files: []string{}, Exempt: []string{}}
	if !off {
		e.Severity = wire.SeverityError
	}
	return e
}

func rooted(entries ...wire.BuildEntry) []wire.BuildPackage {
	return []wire.BuildPackage{{Folder: "", Tags: []string{}, Entries: entries}}
}

func ownFile(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

func built(t *testing.T, req wire.BuildRequest) wire.BuildResponse {
	t.Helper()
	resp, err := Gitleaks{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func whys(resp wire.BuildResponse) string {
	var out []string
	for _, n := range resp.NotDone {
		out = append(out, n.Rule+": "+n.What+": "+n.Why)
	}
	return strings.Join(out, "\n")
}

// TestBuildFileAndLine: an entry switched off is in disabledRules, and the line extends the built file in the config
// gitleaks reads, or in a new one.
func TestBuildFileAndLine(t *testing.T) {
	for name, files := range map[string][]wire.File{
		"no config": {},
		"own rules": {ownFile(".gitleaks.toml", "[[rules]]\nid = \"mine\"\nregex = '''x'''\n")},
		"built":     {ownFile(".gitleaks.toml", "[extend]\npath = \"./.gragas/presets/gitleaks/gitleaks.toml\"\n")},
	} {
		req := buildOf("mine", rooted(entry("generic-api-key", true, "a.1"), entry("aws-access-token", false, "b.1")))
		req.Own = files
		resp := built(t, req)
		want := []wire.AddLine{{File: ".gitleaks.toml", At: "/extend/path", Form: wire.FormString, Target: ".gragas/presets/gitleaks/gitleaks.toml"}}
		if !reflect.DeepEqual(resp.Lines, want) || len(resp.NotDone) != 0 {
			t.Errorf("%s: lines %+v, not done %s", name, resp.Lines, whys(resp))
		}
		if resp.Files[0].Text != "# mine\n[extend]\nuseDefault = true\ndisabledRules = [\"generic-api-key\"]\n" {
			t.Errorf("%s: %q", name, resp.Files[0].Text)
		}
	}
}

// TestBuildKeptConfig: a config that cannot take the line gets none, and only what it leaves undone is named.
func TestBuildKeptConfig(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"default rules": {"[extend]\nuseDefault = true\n", "a.1: the entry: .gitleaks.toml sets useDefault"},
		"another file":  {"[extend]\npath = \"base.toml\"\n", "a.1: the entry: .gitleaks.toml extends another file"},
		"not TOML":      {"[", "b.1: the entry: .gitleaks.toml is not read"},
		"switched off":  {"[extend]\nuseDefault = true\ndisabledRules = [\"aws-access-token\"]\n", "b.1: the entry: .gitleaks.toml switches aws-access-token off"},
	} {
		req := buildOf("", rooted(entry("generic-api-key", true, "a.1"), entry("aws-access-token", false, "b.1")))
		req.Own = []wire.File{ownFile(".gitleaks.toml", c.text)}
		resp := built(t, req)
		if len(resp.Lines) != 0 || !strings.Contains(whys(resp), c.want) {
			t.Errorf("%s: lines %+v, not done:\n%s", name, resp.Lines, whys(resp))
		}
	}
}

// TestBuildNotDone: nothing is switched off for a rule left out or reported, and what one config cannot hold is named.
func TestBuildNotDone(t *testing.T) {
	e := entry("aws-access-token", false, "b.1")
	e.Trial, e.Exempt = true, []string{"x"}
	req := buildOf("", append(rooted(e, entry("no-such-id", false, "c.1")),
		wire.BuildPackage{Folder: "web", Tags: []string{}, Entries: []wire.BuildEntry{entry("generic-api-key", true, "d.1")}}))
	req.LeftOut = []wire.RuleLeftOut{{Rule: "l.1", Folders: []string{}}}
	req.Level = []wire.RuleLevel{{Rule: "r.1", Level: wire.SetReport, Folders: []string{}}, {Rule: "w.1", Level: wire.SetWarn, Folders: []string{}}}
	resp := built(t, req)
	got := whys(resp)
	for _, want := range []string{"b.1: exempt:", "b.1: the warning level:", "c.1: the entry: no default rule", "d.1: the entry: gitleaks reads one config",
		"l.1: leaving out:", "r.1: the report level:", "w.1: the warning level:"} {
		if !strings.Contains(got, want) {
			t.Errorf("not done has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(resp.Files[0].Text, "disabledRules") || len(resp.Files) != 2 {
		t.Errorf("files %+v", resp.Files)
	}
}

// TestBuildRefusal: a refusal points at the entry it is of.
func TestBuildRefusal(t *testing.T) {
	e := entry("generic-api-key", false, "a.1")
	e.Value = wire.Value(`"x"`)
	_, err := Gitleaks{}.Build(buildOf("", rooted(entry("aws-access-token", false, "b.1"), e)))
	refused, ok := err.(*wire.Error)
	if !ok || refused.Path != "/packages/0/entries/1/value" {
		t.Errorf("%v", err)
	}
}

// TestCompare: a default rule switched off is weaker, one the entries switch off is covered, a config with no default
// rules is weaker, and a rule of the project's own is extra.
func TestCompare(t *testing.T) {
	packages := rooted(entry("generic-api-key", true, "a.1"), entry("aws-access-token", false, "b.1"))
	file := built(t, buildOf("", packages)).Files[0]
	text := "[extend]\ndisabledRules = [\n  \"generic-api-key\",\n  \"aws-access-token\",\n]\n\n[[rules]]\nid = \"mine\"\nregex = '''x'''\n"
	resp, err := Gitleaks{}.Compare(wire.CompareRequest{ToolVersion: "8.30.1", Packages: packages,
		Built: []wire.File{ownFile(".gragas/presets/gitleaks/gitleaks.toml", file.Text)}, Own: []wire.File{ownFile(".gitleaks.toml", text), ownFile("other.toml", "")}, Results: []wire.Result{}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range resp.Lines {
		got = append(got, strings.Join([]string{l.Rule, string(l.Verdict), string(l.Theirs)}, " "))
	}
	want := []string{`b.1 weaker "no default rules"`, `b.1 weaker "aws-access-token off"`, `a.1 covered "generic-api-key off"`, ` extra "mine"`}
	if !reflect.DeepEqual(got, want) || len(resp.Missing) != 0 || len(resp.Unread) != 1 {
		t.Errorf("lines %q, missing %+v, unread %+v", got, resp.Missing, resp.Unread)
	}
	if l := resp.Lines[1]; l.Line != 2 || l.EndLine != 5 {
		t.Errorf("disabledRules at %d to %d", l.Line, l.EndLine)
	}
	if l := resp.Lines[3]; l.Line != 7 || l.EndLine != 9 {
		t.Errorf("the rule at %d to %d", l.Line, l.EndLine)
	}
}

// TestExtendsBuilt: a config that extends the built file, which was not given with it, has that file read before the
// run, and its entries are those of the pair.
func TestExtendsBuilt(t *testing.T) {
	cfg := []wire.Config{conf(".gitleaks.toml", "[extend]\npath = \".gragas/presets/gitleaks/gitleaks.toml\"\n")}
	plan, err := planOf(t, cfg...)
	if err != nil || len(plan.Steps) != 2 || plan.Steps[0].Read == nil || plan.Steps[0].Read.Glob != builtPath {
		t.Fatalf("plan %+v, %v", plan, err)
	}
	read := wire.Result{Kind: wire.KindRead, Files: []wire.File{ownFile(builtPath, "[extend]\nuseDefault = true\ndisabledRules = [\"generic-api-key\"]\n")}}
	resp, err := Gitleaks{}.Entries(wire.EntriesRequest{Gathered: gathered(cfg, read, ran(0, "[]\n", "", false)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	on := map[string]bool{}
	for _, e := range resp.Entries {
		on[e.Key] = e.On
	}
	if on["generic-api-key"] || !on["aws-access-token"] {
		t.Errorf("entries %d, generic-api-key on %v", len(on), on["generic-api-key"])
	}
	if _, err := (Gitleaks{}).Entries(wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Target: "source"}); err == nil {
		t.Error("entries with no built file read")
	}
}
