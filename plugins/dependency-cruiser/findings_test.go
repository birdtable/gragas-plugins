package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// cruise is the plugin's read of one run's report over the fixtures, the scratch folder being dir.
func cruise(t *testing.T, dir, report string, fixtures ...string) wire.FindingsResponse {
	t.Helper()
	return cruiseAfter(t, info, dir, report, fixtures...)
}

// info is what `depcruise --info` prints about the extensions, .vue having no compiler here.
const info = "\n  ✔ transpiler-less\n\n    ✔ extension\n    - ---------\n    ✔ .js\n    \x1b[32m✔\x1b[39m .ts\n    ✔ .d.ts\n    x .vue\n"

// cruiseAfter is cruise with the output of the info run that comes before it, none when empty.
func cruiseAfter(t *testing.T, told, dir, report string, fixtures ...string) wire.FindingsResponse {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	exit, whole := 0, false
	run := wire.Result{Kind: wire.KindRun, Exit: &exit, Cut: &whole, Stdout: &wire.Bytes{Data: []byte(report)}, Stderr: &wire.Bytes{}, Files: []wire.File{}}
	have := []wire.Result{run}
	if told != "" {
		first := run
		first.Stdout = &wire.Bytes{Data: []byte(told)}
		have = []wire.Result{first, run}
	}
	got, err := p.Findings(wire.FindingsRequest{Gathered: wire.Gathered{ToolVersion: "18.9.0", Scratch: dir, Config: []wire.Config{}, Have: have}, Fixtures: fixtures})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// report is a report of one violation from a module, over the modules.
func report(from string, modules ...string) string {
	var list []string
	for _, m := range modules {
		list = append(list, `{"source":"`+m+`"}`)
	}
	return `{"modules":[` + strings.Join(list, ",") + `],"summary":{"violations":[{"from":"` + from + `","rule":{"name":"no-circular","severity":"error"}}]}}`
}

// TestAFindingIsOnItsFile holds a finding to the fixture's own name, in a subfolder too, under a POSIX scratch folder
// and under a Windows one that the request names with /.
func TestAFindingIsOnItsFile(t *testing.T) {
	for name, run := range map[string]struct{ scratch, file string }{
		"relative":          {"/s", "src/a.js"},
		"absolute":          {"/s", "/s/src/a.js"},
		"windows, relative": {"C:/s", `src\\a.js`},
		"windows, absolute": {"C:/s", `C:\\s\\src\\a.js`},
	} {
		got := cruise(t, run.scratch, report(run.file, run.file), "src/a.js")
		if !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "src/a.js" {
			t.Errorf("%s: got %+v, want one finding on src/a.js", name, got)
		}
	}
}

// listed is a report that lists a.js as read and then the entries.
func listed(entries string) string {
	return `{"modules":[{"source":"a.js"},` + entries + `],"summary":{"violations":[{"from":"a.js","rule":{"name":"no-circular","severity":"error"}}]}}`
}

// TestAFixtureListedUnreadAndThenReadWasCruised: the tool may list a file twice, once unread because another imports
// it, and once read because it was given by name.
func TestAFixtureListedUnreadAndThenReadWasCruised(t *testing.T) {
	got := cruise(t, "/s", listed(`{"source":"b.ts","followable":false},{"source":"b.ts"}`), "a.js", "b.ts")
	if !got.Ran || len(got.Findings) != 1 || got.Findings[0].Path != "a.js" {
		t.Errorf("got %+v, want one finding on a.js", got)
	}
}

// TestAFixtureThatWasNotCruisedDidNotRun: a fixture that the module list does not hold is not clean.
func TestAFixtureThatWasNotCruisedDidNotRun(t *testing.T) {
	for name, run := range map[string]struct{ scratch, out, why string }{
		"left out":        {"/s", report("a.js", "a.js"), "listed no module for b.ts"},
		"no modules":      {"/s", `{"summary":{"violations":[]}}`, "listed no module for a.js"},
		"a resolved name": {"/var/s", report("/private/var/s/a.js", "/private/var/s/a.js"), "not under the scratch folder"},
		"not followable":  {"/s", listed(`{"source":"b.ts","followable":false}`), "listed no module for b.ts"},
		"not resolved":    {"/s", listed(`{"source":"b.ts","couldNotResolve":true}`), "listed no module for b.ts"},
		"do not follow":   {"/s", listed(`{"source":"b.ts","matchesDoNotFollow":true}`), "listed no module for b.ts"},
	} {
		got := cruise(t, run.scratch, run.out, "a.js", "b.ts")
		if got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, run.why) {
			t.Errorf("%s: got %+v, want not run: %s", name, got, run.why)
		}
	}
}

// TestAFixtureWithNoCompilerDidNotRun: the info run says which extensions the tool reads, and a fixture of another one
// did not run.
func TestAFixtureWithNoCompilerDidNotRun(t *testing.T) {
	for name, run := range map[string]struct{ told, fixture, why string }{
		"no compiler": {info, "a.vue", "no compiler for a.vue"},
		"no info run": {"", "a.js", "which files it can read"},
		"no table":    {"ERROR: nothing", "a.js", "which files it can read"},
	} {
		got := cruiseAfter(t, run.told, "/s", report(run.fixture, run.fixture), run.fixture)
		if got.Ran || len(got.Findings) != 0 || !strings.Contains(got.Why, run.why) {
			t.Errorf("%s: got %+v, want not run: %s", name, got, run.why)
		}
	}
}

// TestTheInfoRunComesBeforeTheCruise: the cruise stays the last run, which the declarative read takes.
func TestTheInfoRunComesBeforeTheCruise(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Plan(wire.PlanRequest{For: wire.ForRun, Target: "source", Fixtures: []string{"a.js"}, Gathered: wire.Gathered{ToolVersion: "18.9.0",
		Config: []wire.Config{{Path: ".dependency-cruiser.json", Data: &wire.Bytes{Data: []byte(`{}`)}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Steps) != 2 || got.Steps[0].Run == nil || !slices.Equal(got.Steps[0].Run.Argv, []string{"--info"}) || got.Steps[0].Run.Level != wire.LevelIsolated {
		t.Fatalf("got %+v, want the info run first", got.Steps)
	}
}

// TestAReportThatSaysBabelConfigIsNotRun: the findings read the key in the report too.
func TestAReportThatSaysBabelConfigIsNotRun(t *testing.T) {
	said := func(value string) string {
		return `{"modules":[{"source":"a.js"}],"summary":{"violations":[],"optionsUsed":{"babelConfig":` + value + `}}}`
	}
	got := cruise(t, "/s", said(`{"fileName":".babelrc"}`), "a.js")
	if got.Ran || !strings.Contains(got.Why, "babelConfig") {
		t.Errorf("got %+v, want not run, naming babelConfig", got)
	}
	if got = cruise(t, "/s", said(`null`), "a.js"); !got.Ran {
		t.Errorf("got %+v, want a run: null names no file", got)
	}
}

// TestAReportThatSaysExtraExtensionsIsNotRun: a report that names extensions to scan ends the run; none, or an empty
// list, does not.
func TestAReportThatSaysExtraExtensionsIsNotRun(t *testing.T) {
	said := func(value string) string {
		return `{"modules":[{"source":"a.js"}],"summary":{"violations":[],"optionsUsed":{"extraExtensionsToScan":` + value + `}}}`
	}
	got := cruise(t, "/s", said(`[".md"]`), "a.js")
	if got.Ran || !strings.Contains(got.Why, "extraExtensionsToScan") {
		t.Errorf("got %+v, want not run, naming extraExtensionsToScan", got)
	}
	for _, none := range []string{`null`, `[]`} {
		if got = cruise(t, "/s", said(none), "a.js"); !got.Ran {
			t.Errorf("%s: got %+v, want a run", none, got)
		}
	}
}

// TestAModuleMarkedAsNodesOwnIsOnTheList: a module or a dependency the report marks as core has a name of Node's, with
// node: or without it; a name that only node: reaches needs it.
func TestAModuleMarkedAsNodesOwnIsOnTheList(t *testing.T) {
	over := func(more string) string {
		return `{"modules":[{"source":"a.js","dependencies":[` + more + `]}],"summary":{"violations":[]}}`
	}
	dep := func(module, resolved string) string {
		return `{"module":"` + module + `","resolved":"` + resolved + `","coreModule":true}`
	}
	for _, d := range []string{dep("fs", "fs"), dep("node:fs/promises", "fs/promises"), dep("node:test", "test"), dep("node:test", "node:test")} {
		if got := cruise(t, "/s", over(d), "a.js"); !got.Ran {
			t.Errorf("%s: got %+v, want a run", d, got)
		}
	}
	for name, report := range map[string]string{
		"left-out":      over(dep("left-out", "left-out")),
		"test":          over(dep("test", "test")),
		"node:left-out": over(dep("node:left-out", "left-out")),
		"other":         `{"modules":[{"source":"a.js"},{"source":"other","coreModule":true}],"summary":{"violations":[]}}`,
	} {
		if got := cruise(t, "/s", report, "a.js"); got.Ran || !strings.Contains(got.Why, name) {
			t.Errorf("%s: got %+v, want not run, naming it", name, got)
		}
	}
}

// TestANodeModuleNotMarkedAsCoreIsNotRun: a dependency written as one of Node's own has the mark, or the run ends.
func TestANodeModuleNotMarkedAsCoreIsNotRun(t *testing.T) {
	for module, resolved := range map[string]string{"fs": "fs", "node:test": "node:test", "events": "node_modules/events/events.js", "punycode": "punycode", "node:fs": "node_modules/fs/index.js"} {
		got := cruise(t, "/s", `{"modules":[{"source":"a.js","dependencies":[{"module":"`+module+`","resolved":"`+resolved+`"}]}],"summary":{"violations":[]}}`, "a.js")
		if got.Ran || !strings.Contains(got.Why, module) {
			t.Errorf("%s: got %+v, want not run, naming it", module, got)
		}
	}
	for _, d := range []string{`"module":"./path","resolved":"path"`, `"module":"test","resolved":"node_modules/test/index.js"`} {
		if got := cruise(t, "/s", `{"modules":[{"source":"a.js","dependencies":[{`+d+`}]}],"summary":{"violations":[]}}`, "a.js"); !got.Ran {
			t.Errorf("%s: got %+v, want a run: it is not Node's name as written", d, got)
		}
	}
}
