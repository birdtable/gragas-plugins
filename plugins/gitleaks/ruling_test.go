package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func planOf(t *testing.T, config ...wire.Config) (wire.PlanResponse, error) {
	t.Helper()
	return Gitleaks{}.Plan(wire.PlanRequest{Gathered: gathered(config), For: wire.ForConfig, Target: "source"})
}

// TestPresetStatesTheWorkingFolder: the preset op's answer prints the stated cwd line, the mark stands in the first
// line of the file it writes, and the file is gitleaks.toml reading the default rules.
func TestPresetStatesTheWorkingFolder(t *testing.T) {
	resp, err := Gitleaks{}.Preset(wire.PresetRequest{ToolVersion: "8.30.1", Mark: "mine", Inputs: []wire.File{}, Entries: []wire.PresetEntry{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Notes) != 1 || resp.Notes[0] != cwdLine || !strings.Contains(cwdLine, "scratch folder as its working folder") {
		t.Errorf("notes %q do not state the working folder", resp.Notes)
	}
	if len(resp.Files) != 1 || resp.Files[0].Path != "gitleaks.toml" || resp.Files[0].Text != "# mine\n[extend]\nuseDefault = true\n" {
		t.Errorf("preset files %+v", resp.Files)
	}
}

// TestRelativeExtendPathResolvesInside: a relative [extend] path names a file under the working folder; with that file
// in the config set the plan is whole, and the entries are the defaults, its rules but those disabledRules names, and the config's own.
func TestRelativeExtendPathResolvesInside(t *testing.T) {
	cfg := []wire.Config{conf(".gitleaks.toml", extendsBase), conf("base.toml", own)}
	if _, err := planOf(t, cfg...); err != nil {
		t.Fatalf("plan refused a relative path that resolves inside: %v", err)
	}
	// ./sub/../base.toml is the same file.
	same := []wire.Config{conf(".gitleaks.toml", strings.Replace(extendsBase, `"base.toml"`, `"./sub/../base.toml"`, 1)), conf("base.toml", own)}
	if _, err := planOf(t, same...); err != nil {
		t.Fatalf("plan refused a path that cleans to a file inside: %v", err)
	}
	resp, err := Gitleaks{}.Entries(wire.EntriesRequest{Gathered: gathered(cfg, ran(0, "[]\n", "", false)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	on := map[string]bool{}
	for _, e := range resp.Entries {
		on[e.Key] = e.On
	}
	if _, helper := on["helper"]; helper || len(on) != len(defaultRules())+3 || !on["planted"] || !on["mine"] {
		t.Errorf("%d entries, want the defaults, planted, mine and the set", len(on))
	}
	// With no such file in the config set the path is refused, naming it.
	if _, err := planOf(t, conf(".gitleaks.toml", extendsBase)); err == nil || !strings.Contains(err.Error(), "base.toml") {
		t.Errorf("a path to a file the set does not hold was not refused by name: %v", err)
	}
}

// TestAbsoluteExtendPathIsRefused: an absolute [extend] path, in either form, is refused, naming the path and the rule.
func TestAbsoluteExtendPathIsRefused(t *testing.T) {
	for _, p := range []string{"/etc/rules.toml", `C:\rules.toml`, `\\host\share\rules.toml`} {
		_, err := planOf(t, conf(".gitleaks.toml", "[extend]\npath = '''"+p+"'''\n"))
		if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "absolute") {
			t.Errorf("%s: want a refusal naming the path and that it is absolute, got %v", p, err)
		}
	}
}

// TestEscapingExtendPathIsRefused: a path that leaves the working folder, directly or after cleaning, is refused.
func TestEscapingExtendPathIsRefused(t *testing.T) {
	for _, p := range []string{"../rules.toml", "a/../../rules.toml", ".."} {
		_, err := planOf(t, conf(".gitleaks.toml", "[extend]\npath = \""+p+"\"\n"))
		if err == nil || !strings.Contains(err.Error(), p) || !strings.Contains(err.Error(), "leaves the working folder") {
			t.Errorf("%s: want a refusal naming the path and that it leaves the folder, got %v", p, err)
		}
	}
}

// baseWithDefaults is a base file that reads the default rules and disables one of them; the main file only names it.
const baseWithDefaults = "[extend]\nuseDefault = true\ndisabledRules = [\"generic-api-key\"]\n\n[[rules]]\nid = \"base-rule\"\nregex = '''BASE_[0-9]{6}'''\n"

// TestBaseFileSettingsShowInTheListing: a base file's useDefault brings the default rules into the entries and its
// disabledRules takes one out, as gitleaks loads the pair, so the listing is the effective config.
func TestBaseFileSettingsShowInTheListing(t *testing.T) {
	main := "[extend]\npath = \"base.toml\"\n"
	resp, err := Gitleaks{}.Entries(wire.EntriesRequest{Gathered: gathered([]wire.Config{conf(".gitleaks.toml", main), conf("base.toml", baseWithDefaults)}, ran(0, "[]\n", "", false)), Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	on := map[string]bool{}
	for _, e := range resp.Entries {
		on[e.Key] = e.On
	}
	if !on["base-rule"] {
		t.Error("the base file's own rule is not on")
	}
	if on["generic-api-key"] {
		t.Error("generic-api-key, which the base file disables, is on")
	}
	if _, ok := on["generic-api-key"]; !ok {
		t.Error("generic-api-key, a default rule, is missing: the base file's useDefault did not carry into the listing")
	}
	if !on["aws-access-token"] {
		t.Error("a default rule the base file leaves on is not on")
	}
}

// TestMarkWithALineBreakIsRefused: the mark is written into a comment line, so a line break in it would begin a line
// of TOML the plugin did not write. A control character is refused at /mark, and a plain mark is written.
func TestMarkWithALineBreakIsRefused(t *testing.T) {
	for _, mark := range []string{"one\n[extend]\npath = \"/etc/x\"", "one\r\ntwo", "bell\a", "nul\x00"} {
		_, err := Gitleaks{}.Preset(wire.PresetRequest{ToolVersion: "8.30.1", Mark: mark, Inputs: []wire.File{}, Entries: []wire.PresetEntry{}})
		var re *wire.Error
		if !errors.As(err, &re) || re.Path != "/mark" {
			t.Errorf("mark %q: want a refusal at /mark, got %v", mark, err)
		}
	}
	resp, err := Gitleaks{}.Preset(wire.PresetRequest{ToolVersion: "8.30.1", Mark: "tab\there", Inputs: []wire.File{}, Entries: []wire.PresetEntry{}})
	if err != nil || !strings.HasPrefix(resp.Files[0].Text, "# tab\there\n[extend]") {
		t.Errorf("a mark with a tab: %v, %v", resp, err)
	}
}
