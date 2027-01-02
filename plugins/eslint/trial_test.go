package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestATrialBanReadsBackUnderItsRule: a ban under the rule's second name is an entry, and a finding of it is keyed,
// under the core rule. Risk: a trial ban that reports and matches no entry of the rulebook.
func TestATrialBanReadsBackUnderItsRule(t *testing.T) {
	printed := `{"rules":{"trial-bans/no-restricted-imports":[1,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}]}}`
	have := []wire.Result{{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(printed)}}}
	resp, err := readArgs(wire.EntriesResponse{Entries: []wire.Entry{{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityWarning}}}, have)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) != 1 || resp.Entries[0].Key != "no-restricted-imports:trial" || resp.Entries[0].Severity != wire.SeverityWarning {
		t.Errorf("the entry reads as %+v", resp.Entries)
	}
	// the printed rule says error: under the second name that is still a warning, and the core rule's entry wins
	printed = `{"rules":{"trial-bans/no-restricted-imports":[2,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}],"no-restricted-imports":[2,{"paths":[{"name":"moment","message":"[ts.imports.5/trial]"}]}]}}`
	have[0].Stdout.Data = []byte(printed)
	resp, err = readArgs(wire.EntriesResponse{Entries: []wire.Entry{
		{Key: "no-restricted-imports", On: true, Severity: wire.SeverityError},
		{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityError},
	}}, have)
	if err != nil || len(resp.Entries) != 1 || resp.Entries[0].Severity != wire.SeverityError {
		t.Errorf("a ban under both names reads as %+v, %v", resp.Entries, err)
	}
	resp, err = readArgs(wire.EntriesResponse{Entries: []wire.Entry{{Key: "trial-bans/no-restricted-imports", On: true, Severity: wire.SeverityError}}}, have)
	if err != nil || len(resp.Entries) != 1 || resp.Entries[0].Severity != wire.SeverityWarning {
		t.Errorf("a ban under the second name alone reads as %+v, %v", resp.Entries, err)
	}
	if got := coreRule("trial-bans/no-restricted-syntax"); got != syntaxRule {
		t.Errorf("a finding under the second name is keyed %q", got)
	}
	if got := coreRule("trial-bans/eqeqeq"); got != "trial-bans/eqeqeq" {
		t.Errorf("a rule that holds no bans is renamed to %q", got)
	}
}

// TestTrialBansBesideAnEnforcedOne: trial bans of two severities are written as warnings beside the enforced ban, and
// an entry keyed under the second name is refused by name. Risk: a trial that stops a release, an entry written over.
func TestTrialBansBesideAnEnforcedOne(t *testing.T) {
	ban := func(name, severity, trial string) string {
		return `{"key":"no-restricted-imports:` + name + `","rules":["r.1"],"severity":"` + severity + `","target":"source","trial":` + trial + `,"options":{"paths":[{"name":"` + name + `"}]}}`
	}
	text := presetOf(t, presetRequest(ban("moment", "error", "false"), ban("lodash", "error", "true"), ban("axios", "warning", "true")))
	if !strings.Contains(text, "trial-bans/no-restricted-imports") {
		t.Errorf("no trial bans in the preset:\n%s", text)
	}
	for _, key := range []string{"trial-bans/eqeqeq", "trial-bans/no-restricted-imports"} {
		out := answer(t, presetRequest(ban("moment", "error", "false"), entry(key, "error", "")))
		if !strings.Contains(string(out), `"refused"`) || !strings.Contains(string(out), key) {
			t.Errorf("%s: answered %s, want it refused by name", key, out)
		}
	}
}

// TestARuleOnTrialIsHeldAtWarn: a rule on trial is written as warn, so compare takes warn and error as the entry, and
// off or a looser limit as weaker. An entry that is not on trial is judged as before. Risk: a project that holds the
// built file alone, or writes its level again, reads as weaker.
func TestARuleOnTrialIsHeldAtWarn(t *testing.T) {
	entry := func(key string, trial bool, value, options string) packageEntry {
		return packageEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Trial: trial,
			Value: wire.Value(value), Options: wire.Value(options), Rules: []string{"r.1"}}}
	}
	plain := func(trial bool) packageEntry { return entry("no-console", trial, "", "") }
	limit := entry("max-depth", true, "3", "")
	ban := entry("no-restricted-imports:moment", true, "", `{"paths":[{"name":"moment"}]}`)
	const banned = `{"no-restricted-imports":[1,{"paths":[{"name":"moment","message":"[r.1/moment]"}]}]}`
	enforced := entry("no-restricted-imports:dayjs", false, "", `{"paths":[{"name":"dayjs"}]}`)
	enforced.Rules = []string{"r.2"}
	const both = `{"no-restricted-imports":[2,{"paths":[{"name":"dayjs","message":"[r.2/dayjs]"}]}],"trial-bans/no-restricted-imports":[1,{"paths":[{"name":"moment","message":"[r.1/moment]"}]}]}`
	importing := "import preset from \"" + builtTarget + "\";\n\nexport default [...preset"
	for name, c := range map[string]struct {
		entry                 packageEntry
		written, built, print string
		want                  string
	}{
		"on trial, at warn":                   {plain(true), "", `{"no-console":[1]}`, `{"no-console":[1]}`, "r.1 covered"},
		"on trial, at error":                  {plain(true), "", `{"no-console":[1]}`, `{"no-console":[2]}`, "r.1 covered"},
		"on trial, off":                       {plain(true), "", `{"no-console":[1]}`, `{"no-console":[0]}`, "r.1 weaker"},
		"on trial, a looser limit":            {limit, "", `{"max-depth":[1,3]}`, `{"max-depth":[1,5]}`, "r.1 weaker"},
		"not on trial, at warn":               {plain(false), "", `{"no-console":[2]}`, `{"no-console":[1]}`, "r.1 weaker"},
		"on trial, warn written":              {plain(true), `{files: ["**/*.test.ts"], rules: {"no-console": "warn"}}`, `{"no-console":[1]}`, `{"no-console":[1]}`, "r.1 covered"},
		"on trial, warn written, options":     {plain(true), `{files: ["**/*.test.ts"], rules: {"no-console": ["warn", {allow: []}]}}`, `{"no-console":[1]}`, `{"no-console":[1]}`, "r.1 weaker"},
		"on trial, a looser limit for a part": {limit, `{files: ["**/*.test.ts"], rules: {"max-depth": ["warn", 10]}}`, `{"max-depth":[1,3]}`, `{"max-depth":[1,3]}`, "r.1 weaker"},
		"on trial, off written for a part":    {plain(true), `{files: ["**/*.test.ts"], rules: {"no-console": "off"}}`, `{"no-console":[1]}`, `{"no-console":[1]}`, "r.1 weaker"},
		"a ban on trial, as built":            {ban, "", banned, banned, "r.1 covered"},
		"a ban on trial beside another":       {ban, "", both, both, "r.2 covered; r.1 covered"},
	} {
		packages := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{c.entry}}}
		if c.built == both {
			packages[0].Entries = []packageEntry{enforced, c.entry}
		}
		built := builtOf(t, "", packages...)
		config := importing + "];\n"
		if c.written != "" {
			config = importing + ", " + c.written + "];\n"
		}
		out, err := buildPlugin(t).Compare(wire.CompareRequest{
			ToolVersion:  "10.16.0",
			Packages:     packages,
			Built:        []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
			Own:          []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
			Results:      planned(t, builtPath, config, built, c.print),
			BuiltResults: planned(t, builtRead, built, built, c.built),
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			if l.Rule != "" {
				got = append(got, l.Rule+" "+string(l.Verdict))
			}
		}
		for _, m := range out.Missing {
			got = append(got, m.Rule+" missing")
		}
		for _, u := range out.Unread {
			got = append(got, "unread "+u.Why)
		}
		for _, u := range out.Unseen {
			got = append(got, "unseen "+u.Why)
		}
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%s: compare = %q, want %q", name, got, c.want)
		}
	}
}

// TestTrialBansOfTwoPlacesShareOnePlugin: ESLint refuses two objects under one plugin name on a file, so every object
// that holds trial bans takes the same one. The case's two places share the files under src/preview. Risk: a project with two such places where ESLint lints no file.
func TestTrialBansOfTwoPlacesShareOnePlugin(t *testing.T) {
	request := caseRequest(t, "129-build-trial-bans-in-two-places")
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer(t, request), &resp); err != nil || len(resp.Ok.Files) == 0 {
		t.Fatalf("no file: %v %s", err, answer(t, request))
	}
	text := resp.Ok.Files[0].Text
	if n := strings.Count(text, `"trial-bans": trialBans`); n < 2 {
		t.Fatalf("want two objects that take the one plugin, got %d:\n%s", n, text)
	}
	if n := strings.Count(text, "const trialBans = "); n != 1 || strings.Contains(text, `"trial-bans": {`) {
		t.Errorf("the plugin is defined %d times, or inline:\n%s", n, text)
	}
}
