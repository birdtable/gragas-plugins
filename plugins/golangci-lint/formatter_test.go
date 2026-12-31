package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func formatter(name string, severity wire.Severity) wire.PresetEntry {
	return wire.PresetEntry{Key: name, Target: "source", Severity: severity, Rules: []string{"code.format.1"}}
}

// switchedOn are the names the file holds under linters.enable and under formatters.enable.
func switchedOn(t *testing.T, text string) (linters, formatters []string) {
	t.Helper()
	var f struct {
		Linters    struct{ Enable []string }
		Formatters struct{ Enable []string }
	}
	if err := json.Unmarshal([]byte(text), &f); err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	return f.Linters.Enable, f.Formatters.Enable
}

// TestABoundFormatterIsSwitchedOn: the tool refuses a formatter under linters.enable, so its entry goes under
// formatters.enable, and neither settings.yml's list nor the project's takes it out.
func TestABoundFormatterIsSwitchedOn(t *testing.T) {
	r := atRoot(settingsOfText(`{"formatters":{"enable":["gofmt"]}}`),
		formatter("gofumpt", wire.SeverityError), wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}})
	r.Own = []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(`{"formatters":{"enable":["gci"]}}`)}}}
	got, err := newTest(t).Build(r)
	if err != nil {
		t.Fatal(err)
	}
	linters, formatters := switchedOn(t, got.Files[0].Text)
	slices.Sort(formatters)
	if !slices.Equal(linters, []string{"errcheck"}) || !slices.Equal(formatters, []string{"gci", "gofmt", "gofumpt"}) {
		t.Fatalf("linters %v, formatters %v\n%s", linters, formatters, got.Files[0].Text)
	}
}

// TestAFormatterTakesNoOptions: its settings are formatters.settings, which settings.yml writes.
func TestAFormatterTakesNoOptions(t *testing.T) {
	e := formatter("gofumpt", wire.SeverityError)
	e.Options = wire.Value(`{"extra-rules":true}`)
	_, err := newTest(t).Build(atRoot(noSettings(), e))
	if err == nil || !strings.Contains(err.Error(), "formatters.settings.gofumpt") {
		t.Fatalf("%v", err)
	}
}

// TestTheReadOfAConfigListsItsFormatters: `linters --json` prints none, so a second run asks for them.
func TestTheReadOfAConfigListsItsFormatters(t *testing.T) {
	p := newTest(t)
	config := cfg(".golangci.yml", `{"version":"2","formatters":{"enable":["gofumpt"]}}`)
	plan, err := planConfig(p, config)
	if err != nil {
		t.Fatal(err)
	}
	var asked []string
	for _, s := range plan.Steps {
		asked = append(asked, s.Run.Argv[0])
	}
	if !slices.Equal(asked, []string{"linters", "formatters"}) {
		t.Fatalf("the steps ask %v", asked)
	}
	first, second := ran(0, 0, ""), ran(1, 0, "")
	first.Stdout = &wire.Bytes{Data: []byte(`{"Enabled":[{"name":"errcheck"}],"Disabled":[]}`)}
	second.Stdout = &wire.Bytes{Data: []byte(`{"Enabled":[{"name":"gofumpt"}],"Disabled":[{"name":"gofmt"}]}`)}
	// The second answer is never done without: not there, failed or unread, the whole read is unreadable.
	failed := second
	exit := 3
	failed.Exit, failed.Stdout = &exit, &wire.Bytes{}
	printing := second
	printing.Exit = &exit
	for name, have := range map[string][]wire.Result{"one run": {first}, "a failed run": {first, failed}, "a failed run that prints": {first, printing}} {
		if got, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "2.15.0", Config: []wire.Config{config}, Have: have}, Target: "source"}); err == nil {
			t.Errorf("%s: read as %v", name, got.Entries)
		}
	}
	bare, err := planConfig(p)
	if err != nil || len(bare.Steps) != 2 {
		t.Fatalf("with no config file: %d steps %v", len(bare.Steps), err)
	}
	for _, have := range [][]wire.Result{{first, second}, {second, first}, nil} {
		got, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "2.15.0", Config: []wire.Config{config}, Have: have}, Target: "source"})
		if err != nil {
			t.Fatal(err)
		}
		on := map[string]bool{}
		for _, e := range got.Entries {
			on[e.Key] = e.On
		}
		if !on["gofumpt"] || on["gofmt"] {
			t.Fatalf("with %d runs: %v", len(have), got.Entries)
		}
	}
}

// TestCompareOfFormatters: the project's own file may add a formatter, may not take paths from a bound one, and what
// it sets for a bound one is not judged. A built file that does not switch a bound one on misses the rule.
func TestCompareOfFormatters(t *testing.T) {
	p := newTest(t)
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: formatter("gofumpt", wire.SeverityError)}}}}
	built := func(text string) []wire.File {
		return []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(text)}}}
	}
	for _, c := range []struct{ own, want string }{
		{`{"formatters":{"enable":["gofumpt"]}}`, "covered"},
		{`{"formatters":{"enable":["gci"]}}`, "extra"},
		{`{"formatters":{"exclusions":{"paths":["^legacy/"]}}}`, "weaker"},
		{`{"formatters":{"exclusions":{"paths":["(^|/)node_modules/"]}}}`, "covered"},
		{`{"formatters":{"settings":{"gofumpt":{"extra-rules":false}}}}`, "unread"},
		{`{"formatters":{"settings":{"gofmt":{"simplify":false}}}}`, "extra"},
		{`{"formatters":{"enable":"gofumpt"}}`, "unread"},
		{`{"formatters":{"exclusions":{"paths":"^legacy/"}}}`, "unread"},
		{`{"formatters":{"enable":["Gofumpt"]}}`, "unread"},
		{`{"linters":{"enable":["gofumpt"]}}`, "unread"},
		{`{"formatters":{"exclusions":{"generated":"lax"}}}`, "weaker"},
		{`{"formatters":{"exclusions":{"generated":"strict"}}}`, "unread"},
		{`{"formatters":{"exclusions":{"generated":"disable"}}}`, "extra"},
	} {
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Built: built(`{"formatters":{"enable":["gofumpt"]}}`),
			Own: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(c.own)}}}})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, l := range got.Lines {
			said = append(said, string(l.Verdict))
		}
		for range got.Unread {
			said = append(said, "unread")
		}
		if fmt.Sprint(said) != "["+c.want+"]" || len(got.Missing) != 0 {
			t.Errorf("%s: %v, missing %v, want %s", c.own, said, got.Missing, c.want)
		}
	}
	got, err := p.Compare(wire.CompareRequest{Packages: packages, Built: built(`{"linters":{"enable":["gofumpt"]}}`)})
	if err != nil || len(got.Missing) != 1 || got.Missing[0].Rule != "code.format.1" {
		t.Fatalf("a built file with no formatter: %+v %v", got.Missing, err)
	}
	// linters.default turns no formatter on.
	got, err = p.Compare(wire.CompareRequest{Packages: packages, Built: built(`{"linters":{"default":"all"}}`)})
	if err != nil || len(got.Missing) != 1 {
		t.Fatalf("every linter on and no formatter: %+v %v", got.Missing, err)
	}
	// The tool takes no formatter's name in other letters.
	got, err = p.Compare(wire.CompareRequest{Packages: packages, Built: built(`{"formatters":{"enable":["Gofumpt"]}}`)})
	if err != nil || len(got.Missing) != 1 {
		t.Fatalf("a formatter in other letters: %+v %v", got.Missing, err)
	}
}

// TestTheToolHasTheFormattersNamed holds the list of formatters to the pinned release, and each name to be no
// linter's, since an entry's key alone says which it is.
func TestTheToolHasTheFormattersNamed(t *testing.T) {
	tool := pinnedTool(t)
	r := tool.Run("formatters", "--json", "--no-config")
	if r.Code != 0 {
		t.Fatalf("exit %d: %s", r.Code, r.Out())
	}
	var printed struct {
		Enabled, Disabled []struct{ Name string }
	}
	if err := json.Unmarshal([]byte(r.Stdout), &printed); err != nil {
		t.Fatalf("%v: %s", err, r.Out())
	}
	var names []string
	for _, f := range append(printed.Enabled, printed.Disabled...) {
		names = append(names, f.Name)
		if slices.Contains(enableable, f.Name) {
			t.Errorf("%s is a linter's name too", f.Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, formatterNames) {
		t.Fatalf("the release has %v, the plugin %v", names, formatterNames)
	}
}

// TestSettingsWriteFormattersNested: a dotted key would stand beside the nested one in the placed file.
func TestSettingsWriteFormattersNested(t *testing.T) {
	_, err := newTest(t).Build(atRoot(settingsOfText(`{"formatters":{"exclusions.paths":["a"]}}`), formatter("gofumpt", wire.SeverityError)))
	if err == nil || !strings.Contains(err.Error(), "as nested objects") {
		t.Fatalf("%v", err)
	}
}

// TestACommentNamesAFormatter: the tool silences a formatter's finding by these, so each is listed under its name.
func TestACommentNamesAFormatter(t *testing.T) {
	src := "package a\n\nvar a = 1 //nolint:gofumpt\nvar b = 1 //nolint:all\n"
	got, err := (&plug{}).Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.go", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil || len(got.Comments) != 2 || !slices.Equal(got.Comments[0].Keys, []string{"gofumpt"}) || len(got.Comments[1].Keys) != 0 {
		t.Fatalf("%+v %v", got.Comments, err)
	}
}

// TestSettingsGiveAFormatterNothingUnderLinters: the tool runs past a block there and says nothing of it.
func TestSettingsGiveAFormatterNothingUnderLinters(t *testing.T) {
	text := `{"linters":{"settings":{"gofumpt":{"extra-rules":true}}}}`
	for name, entry := range map[string]wire.PresetEntry{"bound": formatter("gofumpt", wire.SeverityError), "not bound": formatter("gofmt", wire.SeverityError)} {
		_, err := newTest(t).Build(atRoot(settingsOfText(text), entry))
		if err == nil || !strings.Contains(err.Error(), "formatters.settings.gofumpt") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestAFormatterAtReportIsInTheSecondFile: a formatter's rule at report is no part of the built file, and the
// second file, which then has a formatter and no linter on, is one the tool runs and reports with.
func TestAFormatterAtReportIsInTheSecondFile(t *testing.T) {
	r := atRoot(noSettings(), formatter("gofumpt", wire.SeverityError),
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}})
	r.Level = []wire.RuleLevel{{Rule: "code.format.1", Level: wire.SetReport}}
	got, err := newTest(t).Build(r)
	if err != nil {
		t.Fatal(err)
	}
	var loaded, shown string
	for _, f := range got.Files {
		if f.Role == wire.RoleShown {
			shown += f.Text
		} else {
			loaded += f.Text
		}
	}
	if strings.Contains(loaded, "gofumpt") {
		t.Errorf("the built file holds a formatter at report:\n%s", loaded)
	}
	linters, formatters := switchedOn(t, shown)
	if len(linters) != 0 || !slices.Equal(formatters, []string{"gofumpt"}) {
		t.Fatalf("the second file: linters %v, formatters %v\n%s", linters, formatters, shown)
	}
	// The tool counts gitroot from a repository, which the run's folder is not.
	shown = strings.Replace(shown, `"gitroot"`, `"wd"`, 1)
	if out, code := lint(t, pinnedTool(t), mergeFile, shown, "package p\n\n\nfunc  F() {}\n"); code != 1 || !strings.Contains(out, "gofumpt") {
		t.Errorf("want gofumpt's finding from the second file, exit %d:\n%s\n%s", code, out, shown)
	}
}

// TestTheSecondFileRunsNoFormatterButOneAtReport: a formatter that settings.yml turns on, or one bound and not at
// report, stays in the built file and is no part of the second, which says of itself that it runs its rules alone.
func TestTheSecondFileRunsNoFormatterButOneAtReport(t *testing.T) {
	errcheck := wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"go.err.1"}}
	gofumpt := formatter("gofumpt", wire.SeverityError)
	for _, c := range []struct {
		name, settings, report string
		want                   []string
	}{
		{"turned on by settings.yml", `{"formatters":{"enable":["gofmt"]}}`, "go.err.1", nil},
		// The tool reads a string as rows parted by commas.
		{"turned on by a string", `{"formatters":{"enable":"gofmt,gci"}}`, "go.err.1", nil},
		{"bound and named by settings.yml", `{"formatters":{"enable":["gofumpt"]}}`, "go.err.1", nil},
		{"one at report beside one of settings.yml", `{"formatters":{"enable":["gofmt"]}}`, "code.format.1", []string{"gofumpt"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := atRoot(settingsOfText(c.settings), gofumpt, errcheck)
			r.Level = []wire.RuleLevel{{Rule: c.report, Level: wire.SetReport}}
			got, err := newTest(t).Build(r)
			if err != nil {
				t.Fatal(err)
			}
			var shown string
			for _, f := range got.Files {
				if f.Role == wire.RoleShown {
					shown += f.Text
				}
			}
			if _, formatters := switchedOn(t, shown); !slices.Equal(formatters, c.want) {
				t.Errorf("the second file runs %v, want %v:\n%s", formatters, c.want, shown)
			}
			// The tool takes the file, and reports the badly formatted source only where a formatter is left.
			out, code := lint(t, pinnedTool(t), mergeFile, strings.Replace(shown, `"gitroot"`, `"wd"`, 1), "package p\n\n\nfunc  F() {}\n")
			said := strings.Contains(out, "File is not properly formatted")
			if code > 1 || said != (len(c.want) > 0) {
				t.Errorf("exit %d, a formatter's finding %t:\n%s\n%s", code, said, out, shown)
			}
		})
	}
}
