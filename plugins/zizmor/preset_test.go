package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func pinEntry(options string) wire.PresetRequest {
	return wire.PresetRequest{Entries: []wire.PresetEntry{{Key: unpinned, Severity: wire.SeverityError, Options: wire.Value(options)}}}
}

func TestPresetWritesThePoliciesAndEndsWithEverythingElsePinned(t *testing.T) {
	res, err := Zizmor{}.Preset(pinEntry(`{"any-ref":["o/r/.github/workflows/check.yml","o/r/setup"]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rules":{"unpinned-uses":{"config":{"policies":{"*":"hash-pin","o/r/.github/workflows/check.yml":"ref-pin","o/r/setup":"ref-pin"}}}}}` + "\n"
	if got := res.Files[0]; got.Path != placedName || got.Text != want {
		t.Errorf("the preset is %s %s, not %s", got.Path, got.Text, want)
	}
}

func TestNoListIsTheStrictForm(t *testing.T) {
	for _, options := range []string{"", "null", "{}", `{"any-ref":[]}`, `{"any-ref":null}`} {
		res, err := Zizmor{}.Preset(pinEntry(options))
		if err != nil {
			t.Fatalf("%q: %v", options, err)
		}
		if want := `{"rules":{"unpinned-uses":{"config":{"policies":{"*":"hash-pin"}}}}}` + "\n"; res.Files[0].Text != want {
			t.Errorf("%q: the preset is %s, not %s", options, res.Files[0].Text, want)
		}
	}
}

func TestPresetDisablesTheAuditOfAnEntryThatIsOff(t *testing.T) {
	res, err := Zizmor{}.Preset(wire.PresetRequest{Entries: []wire.PresetEntry{{Key: "template-injection", Off: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"rules":{"template-injection":{"disable":true}}}` + "\n"; res.Files[0].Text != want {
		t.Errorf("the preset is %s, not %s", res.Files[0].Text, want)
	}
}

func TestPresetRefusesEveryListThatIsNotOfExactPaths(t *testing.T) {
	for line, why := range map[string]string{
		`"o"`: "owner alone", `"o/r"`: "repository alone", `"o/r/*"`: "wildcard", `"*"`: "wildcard", `""`: "empty",
		`null`: "empty", `"o/r/a","o/r/a"`: "twice", `"o/r/a","O/R/a"`: "twice", `"o/r/a@main"`: "ref",
		`"o/r//a"`: "segment", `"o/r/../a"`: "segment", `"o/r/a b"`: "character", `7`: "list of paths",
	} {
		_, err := Zizmor{}.Preset(pinEntry(`{"any-ref":[` + line + `]}`))
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: %v, want a refusal that says %q", line, err, why)
		}
	}
}

func TestPresetRefusesAnOptionNoAuditHas(t *testing.T) {
	for _, req := range []wire.PresetRequest{
		pinEntry(`{"policies":["o/r/a"]}`),
		{Entries: []wire.PresetEntry{{Key: "template-injection", Severity: wire.SeverityError, Options: wire.Value(`{"any-ref":["o/r/a"]}`)}}},
	} {
		if _, err := (Zizmor{}).Preset(req); err == nil || !strings.Contains(err.Error(), "no option") {
			t.Errorf("%s: %v, want a refusal", req.Entries[0].Key, err)
		}
	}
}

func TestMergeTakesTheFilledEntryAndNamesWhatTheProjectLoosens(t *testing.T) {
	res, err := Zizmor{}.Merge(wire.MergeRequest{
		Preset:  []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{"unpinned-uses":{},"template-injection":{}}}`)}}},
		Project: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte("rules:\n  template-injection:\n    disable: true\n")}}},
		Entries: pinEntry(`{"any-ref":["o/r/a"]}`).Entries,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rules":{"template-injection":{"disable":true},"unpinned-uses":{"config":{"policies":{"*":"hash-pin","o/r/a":"ref-pin"}}}}}`
	if got := strings.TrimSpace(res.Files[0].Text); got != want {
		t.Errorf("merged is %s, not %s", got, want)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "switches the audit off") {
		t.Errorf("the notes are %q", res.Notes)
	}
}

func TestMergeNamesASeverityTheProjectLowers(t *testing.T) {
	for _, c := range []struct {
		preset, project string
		want            int
	}{
		{"{}", "low", 1},
		{"{}", "informational", 1},
		{"{}", "high", 0},
		{`{"remap":{"severity":"low"}}`, "informational", 1},
		{`{"remap":{"severity":"low"}}`, "low", 0},
		{`{"remap":{"severity":"informational"}}`, "low", 0},
	} {
		res, err := Zizmor{}.Merge(wire.MergeRequest{
			Preset:  []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{"template-injection":` + c.preset + "}}")}}},
			Project: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte("rules:\n  template-injection:\n    remap:\n      severity: " + c.project + "\n")}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Notes) != c.want {
			t.Errorf("%s over %s: the notes are %q, want %d", c.project, c.preset, res.Notes, c.want)
		}
	}
}

func TestMergeKeepsTheHashPinUnderTheProjectsPolicies(t *testing.T) {
	res, err := Zizmor{}.Preset(pinEntry(`{"any-ref":["o/r/a"]}`))
	if err != nil {
		t.Fatal(err)
	}
	preset := []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(res.Files[0].Text)}}}
	for name, c := range map[string]struct{ policies, all, note string }{
		"a path of its own": {"o/r/b: ref-pin", "hash-pin", "what is let through"},
		"everything":        {`"*": any`, "any", "lets everything through"},
	} {
		got, err := Zizmor{}.Merge(wire.MergeRequest{Preset: preset, Project: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte("rules:\n  unpinned-uses:\n    config:\n      policies:\n        " + c.policies + "\n")}}}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Files[0].Text, `"*":"`+c.all+`"`) || !strings.Contains(got.Files[0].Text, `"o/r/a":"ref-pin"`) {
			t.Errorf("%s: merged is %s", name, got.Files[0].Text)
		}
		if len(got.Notes) != 1 || !strings.Contains(got.Notes[0], c.note) {
			t.Errorf("%s: the notes are %q, want one that says %q", name, got.Notes, c.note)
		}
	}
}

func TestMergeRefusesTheProjectsFileAtAnotherPath(t *testing.T) {
	_, err := Zizmor{}.Merge(wire.MergeRequest{
		Preset:  []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Project: []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte("rules: {}\n")}}},
	})
	if err == nil || !strings.Contains(err.Error(), "sent once, at "+placedName) {
		t.Errorf("%v, want a refusal", err)
	}
}

func TestMergeRefusesTwoEntriesOfOneKey(t *testing.T) {
	e := pinEntry("").Entries[0]
	_, err := Zizmor{}.Merge(wire.MergeRequest{
		Preset:  []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Entries: []wire.PresetEntry{e, e},
	})
	if err == nil || !strings.Contains(err.Error(), "two entries") {
		t.Errorf("%v, want a refusal", err)
	}
}

func TestANullOfTheProjectsFileLeavesTheHashPin(t *testing.T) {
	preset := []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{"unpinned-uses":{"config":{"policies":{"*":"hash-pin"}}}}}`)}}}
	for _, under := range []string{"config: null", "config:\n      policies: null", "config:\n      policies:\n        \"*\": null"} {
		got, err := Zizmor{}.Merge(wire.MergeRequest{Preset: preset, Project: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte("rules:\n  unpinned-uses:\n    " + under + "\n")}}}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(got.Files[0].Text, `"*":"hash-pin"`) {
			t.Errorf("%q: merged is %s", under, got.Files[0].Text)
		}
	}
}

func TestMergeNamesAShorterCooldownOfTheProject(t *testing.T) {
	got, err := Zizmor{}.Merge(wire.MergeRequest{
		Preset:  []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Project: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte("rules:\n  dependabot-cooldown:\n    config:\n      days: 1\n")}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Notes) != 1 || !strings.HasPrefix(got.Notes[0], "dependabot-cooldown: ") {
		t.Errorf("the notes are %q, want one of dependabot-cooldown", got.Notes)
	}
}
