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
		if want := `{"rules":{"unpinned-uses":{}}}` + "\n"; res.Files[0].Text != want {
			t.Errorf("%q: the preset is %s, not %s", options, res.Files[0].Text, want)
		}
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
		Project: []wire.File{{Path: mergedFrom, Data: wire.Bytes{Data: []byte("rules:\n  template-injection:\n    disable: true\n")}}},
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
			Project: []wire.File{{Path: mergedFrom, Data: wire.Bytes{Data: []byte("rules:\n  template-injection:\n    remap:\n      severity: " + c.project + "\n")}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Notes) != c.want {
			t.Errorf("%s over %s: the notes are %q, want %d", c.project, c.preset, res.Notes, c.want)
		}
	}
}
