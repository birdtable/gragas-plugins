package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// marks is what a built file says of one shared setting: the names in its message at the top, then in each override
// that sets it, "-" where the setting is off.
func marks(t *testing.T, text string) []string {
	t.Helper()
	type rules struct {
		Files []string                     `json:"files"`
		Rules map[string][]json.RawMessage `json:"rules"`
	}
	var config struct {
		rules
		Overrides []rules `json:"overrides"`
	}
	_, body, _ := strings.Cut(text, "export default ")
	if err := json.Unmarshal([]byte(strings.TrimSuffix(body, ";\n")), &config); err != nil {
		t.Fatalf("%v:\n%s", err, text)
	}
	var out []string
	for i, one := range append([]rules{config.rules}, config.Overrides...) {
		setting, ok := one.Rules[disallowed]
		if !ok {
			continue
		}
		at := ""
		if i > 0 {
			at = strings.Join(one.Files, " ") + " "
		}
		said := "-"
		if setting != nil {
			// a setting set whole has no message, and its mark is empty
			var secondary struct{ Message string }
			if err := json.Unmarshal(setting[1], &secondary); err != nil {
				t.Fatal(err)
			}
			_, said, _ = strings.Cut(secondary.Message, " [")
			said = strings.TrimSuffix(said, "]")
		}
		out = append(out, at+said)
	}
	return out
}

// TestSharedPartsInSomeFiles: a built file's override takes the place of the whole setting, so it holds the parts of
// every file as well, and what Stylelint cannot name is said in not_done with its rule.
func TestSharedPartsInSomeFiles(t *testing.T) {
	part := func(name, value string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: disallowed + ":" + name, Target: "source", Severity: wire.SeverityError,
			Rules: []string{"r." + name}, Value: wire.Value(value)}, Files: files}
	}
	a, b := `{"margin":["x"]}`, `{"color":["red"]}`
	also := part("a", a, "theme/**")
	also.Rules = []string{"r.c"}
	whole := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: disallowed, Target: "source", Severity: wire.SeverityError, Rules: []string{"r.w"}, Value: wire.Value(`{"top":["0"]}`)}}
	left := func(rule, folder string) []wire.RuleLeftOut {
		return []wire.RuleLeftOut{{Rule: rule, Folders: []string{folder}}}
	}
	for _, c := range []struct {
		name    string
		entries []wire.BuildEntry
		left    []wire.RuleLeftOut
		// marks are the settings written, and missed is each rule not done with its folders
		marks, missed []string
	}{
		{"one part everywhere, one in some files", []wire.BuildEntry{part("a", a), part("b", b, "theme/**")}, nil,
			[]string{"r.a/a: margin", "theme/** r.a/a: margin; r.b/b: color"}, nil},
		{"two sets of files that may overlap", []wire.BuildEntry{part("a", a, "theme/**"), part("b", b, "**/*.module.css")}, nil,
			[]string{"theme/** r.a/a: margin", "**/*.module.css r.b/b: color"}, []string{"r.a "}},
		{"a part left out in a folder, the other still on there", []wire.BuildEntry{part("a", a), part("b", b, "theme/**")}, left("r.b", "theme/old"),
			[]string{"r.a/a: margin", "theme/** r.a/a: margin; r.b/b: color", "theme/old/** r.a/a: margin"}, nil},
		{"a part of every file left out in a folder", []wire.BuildEntry{part("a", a), part("b", b, "theme/**")}, left("r.a", "legacy"),
			[]string{"r.a/a: margin", "theme/** r.a/a: margin; r.b/b: color", "legacy/** -"}, []string{"r.b legacy"}},
		{"one of two sets left out in a folder", []wire.BuildEntry{part("a", a, "theme/**"), part("b", b, "lib/**")}, left("r.b", "old"),
			[]string{"theme/** r.a/a: margin", "lib/** r.b/b: color"}, []string{"r.a ", "r.b old"}},
		{"two values of one property", []wire.BuildEntry{part("a", a), part("b", `{"margin":["y"]}`, "theme/**")}, nil,
			[]string{"r.a/a: margin", "theme/** r.a/a: margin"}, []string{"r.b "}},
		{"one key in both, of two rules", []wire.BuildEntry{part("a", a), also}, nil,
			[]string{"r.a/a: margin", "theme/** r.c, r.a/a: margin"}, nil},
		{"the whole setting everywhere, a part in some files", []wire.BuildEntry{whole, part("b", b, "theme/**")}, nil,
			[]string{"", "theme/** r.b/b: color"}, []string{"r.w "}},
	} {
		got, err := Stylelint{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: c.entries}}, LeftOut: c.left})
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		var missed []string
		for _, d := range got.NotDone {
			missed = append(missed, d.Rule+" "+strings.Join(d.Folders, ","))
		}
		slices.Sort(missed)
		if written := marks(t, got.Files[0].Text); !slices.Equal(written, c.marks) || !slices.Equal(missed, c.missed) {
			t.Errorf("%s:\nwritten %q, want %q\nnot done %q, want %q", c.name, written, c.marks, missed, c.missed)
		}
	}
}
