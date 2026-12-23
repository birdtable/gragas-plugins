package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// lint is a findings request over one run of eslint that exited 1 and printed out.
func lint(out string, fixtures ...string) wire.FindingsRequest {
	exit := 1
	return wire.FindingsRequest{ToolVersion: "10.13.0", Scratch: "/s", Fixtures: fixtures,
		Have: []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(out)}}}}
}

// built is the plugin as main serves it.
func built(t *testing.T) plugin.Plugin {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestFindingsOfEveryFile holds a finding of each file to that file, past a file with no message, so a run over
// several files does not read as the first file alone.
func TestFindingsOfEveryFile(t *testing.T) {
	out := `[{"filePath":"/s/a.js","messages":[{"ruleId":"no-debugger","severity":2,"message":"one","line":1,"column":1}]},` +
		`{"filePath":"/s/clean.js","messages":[]},` +
		`{"filePath":"/s/b.js","messages":[{"ruleId":"eqeqeq","severity":1,"message":"two","line":2,"column":3}]}]`
	got, err := built(t).Findings(lint(out, "a.js", "clean.js", "b.js"))
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.Finding{
		{Key: "no-debugger", Message: "one", Path: "a.js", Line: 1, Column: 1, Severity: wire.SeverityError},
		{Key: "eqeqeq", Message: "two", Path: "b.js", Line: 2, Column: 3, Severity: wire.SeverityWarning},
	}
	if !got.Ran || !reflect.DeepEqual(got.Findings, want) {
		t.Fatalf("got ran %v %+v, want %+v", got.Ran, got.Findings, want)
	}
}

// TestFindingsOfAFileWithNoMessage holds a clean file alone to a run that found nothing.
func TestFindingsOfAFileWithNoMessage(t *testing.T) {
	req := lint(`[{"filePath":"/s/clean.js","messages":[]}]`, "clean.js")
	req.Have[0].Exit = new(int)
	got, err := built(t).Findings(req)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Ran || len(got.Findings) != 0 {
		t.Fatalf("got ran %v %+v, want a run with no finding", got.Ran, got.Findings)
	}
}

// TestFindingsOfTheSecondFileAlone holds a run whose second file alone has a finding to that finding.
func TestFindingsOfTheSecondFileAlone(t *testing.T) {
	out := `[{"filePath":"/s/a.js","messages":[]},` +
		`{"filePath":"/s/b.js","messages":[{"ruleId":"no-debugger","severity":2,"message":"two","line":1,"column":1}]}]`
	got, err := built(t).Findings(lint(out, "a.js", "b.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "b.js" {
		t.Fatalf("got ran %v %+v, want one finding on b.js", got.Ran, got.Findings)
	}
}

// TestAFixtureWithNoResultDidNotRun holds a run that answers for some of the files alone, or for a file outside the
// scratch folder in place of one, to not run, naming the file.
func TestAFixtureWithNoResultDidNotRun(t *testing.T) {
	for name, out := range map[string]string{
		"no result":                  `[{"filePath":"/s/a.js","messages":[]}]`,
		"outside the scratch folder": `[{"filePath":"/s/a.js","messages":[]},{"filePath":"/elsewhere/b.js","messages":[]}]`,
		"no results":                 `[]`,
	} {
		t.Run(name, func(t *testing.T) {
			got, err := built(t).Findings(lint(out, "a.js", "b.js"))
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran || !strings.Contains(got.Why, ".js") {
				t.Fatalf("got ran %v %q, want not run, naming the file", got.Ran, got.Why)
			}
		})
	}
}

// TestAFixtureInASubfolder holds a finding of a file in a subfolder to the fixture's own name, under a POSIX scratch
// folder and under a Windows one, where eslint prints backslashes.
func TestAFixtureInASubfolder(t *testing.T) {
	for name, run := range map[string]struct{ scratch, file string }{
		"posix":   {"/s", "/s/src/a.js"},
		"windows": {`C:\s`, `C:\\s\\src\\a.js`},
		// The request names a Windows folder with /, and eslint prints \.
		"windows, the folder with slashes": {`C:/s`, `C:\\s\\src\\a.js`},
		"a share":                          {`//host/s`, `\\\\host\\s\\src\\a.js`},
	} {
		t.Run(name, func(t *testing.T) {
			req := lint(`[{"filePath":"`+run.file+`","messages":[{"ruleId":"no-debugger","severity":2,"message":"m","line":1,"column":1}]}]`, "src/a.js")
			req.Scratch = run.scratch
			got, err := built(t).Findings(req)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "src/a.js" {
				t.Fatalf("got ran %v %q %+v, want one finding on src/a.js", got.Ran, got.Why, got.Findings)
			}
		})
	}
}

// TestAResolvedScratchNameDidNotRun holds a run whose eslint printed the scratch folder by another name, as macOS
// does with /private/var for /var, to not run with the reason: the request says nothing that makes the two one folder.
func TestAResolvedScratchNameDidNotRun(t *testing.T) {
	req := lint(`[{"filePath":"/private/var/s/a.js","messages":[]}]`, "a.js")
	req.Scratch = "/var/s"
	got, err := built(t).Findings(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran || !strings.Contains(got.Why, "not under the scratch folder") {
		t.Fatalf("got ran %v %q, want not run for the folder's name", got.Ran, got.Why)
	}
}

// TestAFileAtTheTopOfAWindowsFolder holds C:/s with C:\s\a.js to the fixture a.js.
func TestAFileAtTheTopOfAWindowsFolder(t *testing.T) {
	req := lint(`[{"filePath":"C:\\s\\a.js","messages":[]}]`, "a.js")
	req.Scratch = "C:/s"
	req.Have[0].Exit = new(int)
	got, err := built(t).Findings(req)
	if err != nil || !got.Ran {
		t.Fatalf("got %+v, %v, want a.js linted", got, err)
	}
}

// TestARunThatExitedOneWithNothingReadDidNotRun holds an exit that says something was wrong, with no finding in any
// result, to not run.
func TestARunThatExitedOneWithNothingReadDidNotRun(t *testing.T) {
	got, err := built(t).Findings(lint(`[{"filePath":"/s/a.js","messages":[]},{"filePath":"/s/b.js","messages":[]}]`, "a.js", "b.js"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran || !strings.Contains(got.Why, "exited 1") {
		t.Fatalf("got ran %v %q, want not run for the exit", got.Ran, got.Why)
	}
}

// TestAConfigWithoutItsBytesIsRefused holds a run whose config was too large to be sent to a refusal: nothing of it
// was read.
func TestAConfigWithoutItsBytesIsRefused(t *testing.T) {
	_, err := built(t).Plan(wire.PlanRequest{For: wire.ForRun, Target: "source", Fixtures: []string{"a.js"},
		Gathered: wire.Gathered{ToolVersion: "10.13.0", Config: []wire.Config{{Path: "eslint.config.js"}}}})
	if msg := refusal(t, err, "/config/0/path"); !strings.Contains(msg, "eslint.config.js") {
		t.Fatalf("refused as %q", msg)
	}
}

// TestARunEndedByASignalDidNotRun holds a run with a negative exit, as gragas may hand on for a tool that a signal
// ended, to not run, whole output and finding or not.
func TestARunEndedByASignalDidNotRun(t *testing.T) {
	req := lint(`[{"filePath":"/s/a.js","messages":[{"ruleId":"no-debugger","severity":2,"message":"one","line":1,"column":1}]}]`, "a.js")
	*req.Have[0].Exit = -1
	got, err := built(t).Findings(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran {
		t.Fatalf("got ran %+v, want not run", got.Findings)
	}
}

// TestFindingsOfADisableComment: every suppressed message is a finding, one that cites a waiver too, and a ban keeps
// the key of its mark.
func TestFindingsOfADisableComment(t *testing.T) {
	by := func(kind, why string) string {
		return `"suppressions":[{"kind":"` + kind + `","justification":"` + why + `"}]}`
	}
	out := `[{"filePath":"/s/a.js","messages":[],"suppressedMessages":[` +
		`{"ruleId":"no-debugger","severity":2,"message":"one","line":2,"column":1,` + by("directive", "") + `,` +
		`{"ruleId":"no-var","severity":2,"message":"two","line":4,"column":3,` + by("directive", "gragas waiver w-1") + `,` +
		`{"ruleId":"no-alert","severity":1,"message":"three","line":6,"column":1,` + by("file", "") + `,` +
		`{"ruleId":"no-restricted-syntax","severity":2,"message":"[book/for-in] four","line":8,"column":1,` + by("directive", "") + `]}]`
	req := lint(out, "a.js")
	req.Have[0].Exit = new(int)
	got, err := built(t).Findings(req)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.Finding{
		{Key: "no-debugger", Message: "one (silenced by a disable comment)", Path: "a.js", Line: 2, Column: 1, Severity: wire.SeverityError},
		{Key: "no-var", Message: "two (silenced by a disable comment: gragas waiver w-1)", Path: "a.js", Line: 4, Column: 3, Severity: wire.SeverityError},
		{Key: "no-alert", Message: "three (silenced by the suppressions file)", Path: "a.js", Line: 6, Column: 1, Severity: wire.SeverityWarning},
		{Key: "no-restricted-syntax:for-in", Message: "[book/for-in] four (silenced by a disable comment)", Path: "a.js", Line: 8, Column: 1, Severity: wire.SeverityError},
	}
	if !got.Ran || !reflect.DeepEqual(got.Findings, want) {
		t.Fatalf("got ran %v %+v, want %+v", got.Ran, got.Findings, want)
	}
}
