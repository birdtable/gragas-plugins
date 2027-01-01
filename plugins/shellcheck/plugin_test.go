package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func entry(key, value string, level wire.Severity, rule string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: target, Severity: level, Rules: []string{rule}}, Files: []string{}, Exempt: []string{}}
	if value != "" {
		e.Value = wire.Value(value)
	}
	return e
}

func build(t *testing.T, entries ...wire.BuildEntry) wire.BuildResponse {
	t.Helper()
	out, err := Shellcheck{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: entries}}})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func conf(text string) []wire.Config {
	return []wire.Config{{Path: ".gragas/presets/shellcheck/run.sh", Data: &wire.Bytes{Data: []byte(text)}}}
}

// TestAPlanAndTheScriptTakeTheSameFlags: a proof of an example lints it as the project's run lints a file.
func TestAPlanAndTheScriptTakeTheSameFlags(t *testing.T) {
	off := entry("SC2068", "", "", "b")
	off.Off = true
	built := build(t, entry(severityKey, `"info"`, wire.SeverityError, "a"), off, entry("SC2250", "", wire.SeverityError, "c"))
	text := built.Files[0].Text
	out, err := Shellcheck{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Config: conf(text)}, For: wire.ForRun, Target: target, Fixtures: []string{"a.sh"}})
	if err != nil || len(out.Steps) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	for i, name := range []string{"first", "second"} {
		argv := out.Steps[i].Run.Argv
		flags := argv[:len(argv)-3]
		if line := "\n" + name + "='" + strings.Join(flags, " ") + "'\n"; !strings.Contains(text, line) {
			t.Errorf("the script does not hold %q", line)
		}
		if !slices.Equal(argv[len(argv)-3:], []string{"--format=json1", "--", "{scratch}/a.sh"}) {
			t.Errorf("the run ends %v", argv)
		}
	}
}

// TestTheBuiltScriptSetsWhatEntriesRead: the lowest level asked holds, a trial rule is a warning, and an edited script
// is not read.
func TestTheBuiltScriptSetsWhatEntriesRead(t *testing.T) {
	trial := entry("SC2086", "", wire.SeverityError, "c")
	trial.Trial = true
	built := build(t, entry(severityKey, `"error"`, wire.SeverityError, "a"), entry(severityKey, `"warning"`, wire.SeverityWarning, "b"), trial)
	var left []string
	for _, n := range built.NotDone {
		left = append(left, n.Rule+" "+n.What)
	}
	if !slices.Equal(left, []string{"b level", "c level"}) {
		t.Errorf("not done: %v", left)
	}
	text := built.Files[0].Text
	out, err := Shellcheck{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(text)}, Target: target})
	if err != nil || len(out.Entries) != 2 {
		t.Fatalf("%+v %v", out, err)
	}
	code, level := out.Entries[0], out.Entries[1]
	if code.Key != "SC2086" || !code.On || code.Severity != wire.SeverityWarning || level.Severity != wire.SeverityError || string(level.Value) != `"warning"` {
		t.Errorf("%+v", out.Entries)
	}
	for _, edited := range []string{text + "exit 0\n", strings.Replace(text, "--severity=warning", "--severity=error", 1), "exit 0\n"} {
		if _, err := (Shellcheck{}).Entries(wire.EntriesRequest{Gathered: wire.Gathered{Config: conf(edited)}, Target: target}); err == nil {
			t.Error("an edited script is read")
		}
	}
}

// TestBuildNamesWhatItCannotCarryOut, and refuses what no entry of it holds.
func TestBuildNamesWhatItCannotCarryOut(t *testing.T) {
	narrow := entry("SC2086", "", wire.SeverityError, "a")
	narrow.Files = []string{"scripts/**"}
	if out := build(t, narrow); len(out.NotDone) != 1 || out.NotDone[0].What != "files" {
		t.Errorf("%+v", out.NotDone)
	}
	off := entry("SC2086", "", "", "a")
	off.Off = true
	if out := build(t, off); len(out.Files) != 1 || out.Files[0].Path != shownName || len(out.NotDone) != 1 {
		t.Errorf("%+v", out)
	}
	for _, bad := range []wire.BuildEntry{
		entry("SC1", "", wire.SeverityError, "a"),
		entry("SC2086", `"x"`, wire.SeverityError, "a"),
		entry(severityKey, "", wire.SeverityError, "a"),
		entry(severityKey, `"all"`, wire.SeverityError, "a"),
		entry(severityKey, `"error"`, "note", "a"),
	} {
		if _, err := (Shellcheck{}).Build(wire.BuildRequest{Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{bad}}}}); err == nil {
			t.Errorf("%s %s %s is built", bad.Key, bad.Value, bad.Severity)
		}
	}
}

// TestFindingsCountsOnlyAFinishedRun: a file that was not read, or a report that does not fit the exit, is no pass.
func TestFindingsCountsOnlyAFinishedRun(t *testing.T) {
	ran := func(exit int, stdout string) wire.Result {
		return wire.Result{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}}
	}
	of := func(runs ...wire.Result) wire.FindingsResponse {
		out, err := Shellcheck{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/s", Have: runs}, Fixtures: []string{"a.sh"}})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	one := `{"comments":[{"file":"/s/a.sh","line":2,"column":1,"level":"warning","code":2086,"message":"m"}]}`
	got := of(ran(1, one))
	want := wire.Finding{Key: severityKey, Message: "SC2086: m", Path: "a.sh", Line: 2, Column: 1, Severity: wire.SeverityError}
	if !got.Ran || len(got.Findings) != 1 || got.Findings[0] != want {
		t.Errorf("%+v", got)
	}
	if clean := of(ran(0, `{"comments":[]}`)); !clean.Ran || len(clean.Findings) != 0 {
		t.Errorf("%+v", clean)
	}
	for _, bad := range [][]wire.Result{
		{}, {ran(0, "")}, {ran(0, "{}")}, {ran(0, one)}, {ran(1, `{"comments":[]}`)}, {ran(2, one)},
		{ran(1, strings.Replace(one, "/s/a.sh", "/s/b.sh", 1))}, {ran(1, one), ran(1, one)},
	} {
		if out := of(bad...); out.Ran {
			t.Errorf("%+v counts", bad)
		}
	}
}

// TestCompareHoldsAnRCFileAgainstTheRules: what turns a check off or lowers the analysis is weaker.
func TestCompareHoldsAnRCFileAgainstTheRules(t *testing.T) {
	entries := []wire.BuildEntry{entry(severityKey, `"warning"`, wire.SeverityError, "a"), entry("SC2250", "", wire.SeverityError, "b")}
	compare := func(text string) wire.CompareResponse {
		out, err := Shellcheck{}.Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Entries: entries}},
			Own:      []wire.File{{Path: ".shellcheckrc", Data: wire.Bytes{Data: []byte(text)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	verdicts := func(out wire.CompareResponse) []string {
		var got []string
		for _, l := range out.Lines {
			got = append(got, string(l.Verdict)+" "+l.Rule)
		}
		return got
	}
	for text, want := range map[string][]string{
		"disable=SC2086\n":                 {"weaker a"},
		"disable=2250\n":                   {"weaker b"},
		"disable=\"SC2086,SC2250\"\n":      {"weaker a", "weaker b"},
		"disable=all\n":                    {"weaker b", "weaker a"},
		"extended-analysis=none\n":         {"weaker b", "weaker a"},
		"extended-analysis=full # why\n":   {"covered "},
		"enable=require-variable-braces\n": {"extra "},
		"source-path=SCRIPTDIR\n":          {"extra "},
	} {
		if got := verdicts(compare(text)); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
	if out := compare("# nothing\n"); len(out.Missing) != 1 || out.Missing[0].Rule != "b" {
		t.Errorf("%+v", out.Missing)
	}
	if out := compare("enable=all\nshell=bash\nnonsense\n"); len(out.Missing) != 0 || len(out.Unread) != 2 {
		t.Errorf("%+v", out)
	}
}

// TestACodeForAnUnreadScriptIsNotOff: with it in --exclude, a script that was not read would pass.
func TestACodeForAnUnreadScriptIsNotOff(t *testing.T) {
	for _, code := range unread {
		off := entry(code, "", "", "b")
		off.Off = true
		_, err := Shellcheck{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{
			Entries: []wire.BuildEntry{entry(severityKey, `"info"`, wire.SeverityError, "a"), off},
		}}})
		if err == nil || !strings.Contains(err.Error(), "cannot be off") {
			t.Errorf("build takes %s off: %v", code, err)
		}
		set := rules{severityKey: {from: "info", level: wire.SeverityError}, code: {}}
		_, err = Shellcheck{}.Plan(wire.PlanRequest{Gathered: wire.Gathered{Config: conf(script(set))}, For: wire.ForRun, Target: target, Fixtures: []string{"a.sh"}})
		if err == nil {
			t.Errorf("a plan takes a script with %s off", code)
		}
	}
}
