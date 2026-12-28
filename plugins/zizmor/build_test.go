package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// buildOf is the request of one package at the root with entries.
func buildOf(own []wire.File, entries ...wire.PresetEntry) wire.BuildRequest {
	pkg := wire.BuildPackage{Tags: []string{}, Entries: []wire.BuildEntry{}}
	for _, e := range entries {
		pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: e, Files: []string{}, Exempt: []string{}})
	}
	return wire.BuildRequest{ToolVersion: "1.32.0", VersionFrom: wire.VersionManifest, Inputs: []wire.File{}, Places: map[string]wire.Value{},
		Packages: []wire.BuildPackage{pkg}, Own: append([]wire.File{}, own...), LeftOut: []wire.RuleLeftOut{}, Level: []wire.RuleLevel{},
		Changed: []wire.RuleChange{}, Shown: []wire.RuleChange{}}
}

func pinned(options string) wire.PresetEntry {
	return wire.PresetEntry{Key: unpinned, Target: "source", Severity: wire.SeverityError, Options: wire.Value(options), Rules: []string{"zizmor." + unpinned}}
}

func pinEntry(options string) wire.BuildRequest { return buildOf(nil, pinned(options)) }

func own(text string) []wire.File {
	return []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(text)}}}
}

func TestBuildWritesThePoliciesAndEndsWithEverythingElsePinned(t *testing.T) {
	res, err := Zizmor{}.Build(pinEntry(`{"any-ref":["o/r/.github/workflows/check.yml","o/r/setup"]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rules":{"unpinned-uses":{"config":{"policies":{"*":"hash-pin","o/r/.github/workflows/check.yml":"ref-pin","o/r/setup":"ref-pin"}}}}}` + "\n"
	if got := res.Files[0]; got.Path != placedName || got.Text != want {
		t.Errorf("the built file is %s %s, not %s", got.Path, got.Text, want)
	}
}

func TestNoListIsTheStrictForm(t *testing.T) {
	for _, options := range []string{"", "null", "{}", `{"any-ref":[]}`, `{"any-ref":null}`} {
		res, err := Zizmor{}.Build(pinEntry(options))
		if err != nil {
			t.Fatalf("%q: %v", options, err)
		}
		if want := `{"rules":{"unpinned-uses":{"config":{"policies":{"*":"hash-pin"}}}}}` + "\n"; res.Files[0].Text != want {
			t.Errorf("%q: the built file is %s, not %s", options, res.Files[0].Text, want)
		}
	}
}

func TestBuildDisablesTheAuditOfAnEntryThatIsOff(t *testing.T) {
	res, err := Zizmor{}.Build(buildOf(nil, wire.PresetEntry{Key: "template-injection", Target: "source", Off: true, Rules: []string{"r"}}))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"rules":{"template-injection":{"disable":true}}}` + "\n"; res.Files[0].Text != want {
		t.Errorf("the built file is %s, not %s", res.Files[0].Text, want)
	}
}

func TestBuildRefusesEveryListThatIsNotOfExactPaths(t *testing.T) {
	for line, why := range map[string]string{
		`"o"`: "owner alone", `"o/r"`: "repository alone", `"o/r/*"`: "wildcard", `"*"`: "wildcard", `""`: "empty",
		`null`: "empty", `"o/r/a","o/r/a"`: "twice", `"o/r/a","O/R/a"`: "twice", `"o/r/a@main"`: "ref",
		`"o/r//a"`: "segment", `"o/r/../a"`: "segment", `"o/r/a b"`: "character", `7`: "list of paths",
	} {
		_, err := Zizmor{}.Build(pinEntry(`{"any-ref":[` + line + `]}`))
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v, want a refusal that says %q", line, err, why)
		}
	}
}

func TestBuildRefusesAnOptionNoAuditHas(t *testing.T) {
	for _, req := range []wire.BuildRequest{
		pinEntry(`{"policies":["o/r/a"]}`),
		buildOf(nil, wire.PresetEntry{Key: "template-injection", Target: "source", Severity: wire.SeverityError, Options: wire.Value(`{"any-ref":["o/r/a"]}`), Rules: []string{"r"}}),
	} {
		if _, err := (Zizmor{}).Build(req); err == nil || !strings.Contains(err.Error(), "no option") {
			t.Errorf("%s: %v, want a refusal", req.Packages[0].Entries[0].Key, err)
		}
	}
}

func TestBuildMergesTheProjectsFileAndKeepsTheHashPin(t *testing.T) {
	for _, under := range []string{"config: null", "config:\n      policies: null", "config:\n      policies:\n        \"*\": null"} {
		got, err := Zizmor{}.Build(buildOf(own("rules:\n  unpinned-uses:\n    "+under+"\n"), pinned("")))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Files[0].Text, `"*":"hash-pin"`) {
			t.Errorf("%q: built is %s", under, got.Files[0].Text)
		}
	}
}

// TestBuildJoinsThePackages: zizmor has one config, so an audit stays on while one folder has it on. Risk: a folder
// that leaves a rule out takes it from every folder.
func TestBuildJoinsThePackages(t *testing.T) {
	req := buildOf(nil, pinned(`{"any-ref":["o/r/a","o/r/b"]}`))
	other := buildOf(nil, pinned(`{"any-ref":["o/r/a"]}`)).Packages[0]
	other.Folder = "web"
	req.Packages = append(req.Packages, other)
	req.LeftOut = []wire.RuleLeftOut{{Rule: "zizmor." + unpinned, Folders: []string{"web"}, Until: "2027-01-01"}}
	got, err := Zizmor{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got.Files[0].Text, "disable") || len(got.NotDone) != 1 || got.NotDone[0].What != "leave-out" {
		t.Errorf("built is %s, not done %+v", got.Files[0].Text, got.NotDone)
	}
}

func TestBuildWarnsOfARuleOnTrial(t *testing.T) {
	e := pinned("")
	e.Trial = true
	got, err := Zizmor{}.Build(buildOf(nil, e))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Files[0].Text, `"severity":"low"`) {
		t.Errorf("built is %s", got.Files[0].Text)
	}
}

// A rule at report is one left out: of the whole project its audit is off, of one folder it is not done.
func TestBuildTakesAReportedRuleAsLeftOut(t *testing.T) {
	for name, folders := range map[string][]string{"everywhere": {}, "one folder": {"a"}} {
		req := buildOf(nil, pinned(""))
		other := req.Packages[0]
		req.Packages[0].Folder = "a"
		req.Packages = append(req.Packages, other)
		req.Level = []wire.RuleLevel{{Rule: "zizmor." + unpinned, Level: wire.SetReport, Folders: folders}}
		got, err := Zizmor{}.Build(req)
		if err != nil {
			t.Fatal(err)
		}
		off := strings.Contains(got.Files[0].Text, `"disable":true`)
		if off != (len(folders) == 0) || (len(got.NotDone) > 0) == off {
			t.Errorf("%s: %s, not done %+v", name, got.Files[0].Text, got.NotDone)
		}
	}
}
