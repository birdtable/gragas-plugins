package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// scopedEntry is the comparison of one entry, scoped to files, with the prints of the project's config and of the placed one,
// at the root and in src.
func scopedEntry(t *testing.T, files string, entry wire.PresetEntry, config string, printed, placed, inSrc, placedInSrc []string) compareResponse {
	t.Helper()
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	ran := func(root, src []string) map[string][]wire.Result {
		out := map[string][]wire.Result{}
		for dir, rules := range map[string][]string{"": root, "src": src} {
			for _, r := range rules {
				zero := 0
				out[dir] = append(out[dir], wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + r + `}`)}})
			}
		}
		return out
	}
	return Eslint{p}.compare(compareRequest{
		ToolVersion: "10.16.0",
		Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}},
		Own:         []wire.File{{Path: "eslint.config.mjs"}},
		Packages:    []packageEntries{{Entries: []packageEntry{{Files: []string{files}, PresetEntry: entry}}}},
		Printed:     ran(printed, inSrc),
		Placed:      ran(placed, placedInSrc),
	})
}

// scopedBan is scopedEntry for one ban, with no print of the placed file in src.
func scopedBan(t *testing.T, files, config string, printed, placed []string, inSrc ...string) compareResponse {
	t.Helper()
	return scopedEntry(t, files, theBan(), config, printed, placed, inSrc, nil)
}

func theBan() wire.PresetEntry {
	return wire.PresetEntry{
		Key: "no-restricted-syntax:in", Target: "source", Severity: wire.SeverityError, Rules: []string{"in"},
		Options: wire.Value(`{"selector":"ForInStatement","message":"no in"}`)}
}

const takesOurs = "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset];\n"

// TestCompareSaysNothingOfAScopeNoProbeIsIn: the probed files lie outside src/**, so neither print holds the built
// file's ban for it, and a config that takes that file may hold it: not missing, and unseen.
func TestCompareSaysNothingOfAScopeNoProbeIsIn(t *testing.T) {
	none := []string{`{}`, `{}`}
	for name, placed := range map[string][]string{"with the placed file printed": none, "without": nil} {
		got := scopedBan(t, "src/**", takesOurs, none, placed)
		if len(got.Missing) != 0 || len(got.Lines) != 0 || len(got.Unseen) != 1 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}

// TestCompareSaysMissingOfAScopedBanNothingCouldHold: a config that takes nothing of ours and names the rule nowhere
// holds it in no file, probed or not.
func TestCompareSaysMissingOfAScopedBanNothingCouldHold(t *testing.T) {
	none := []string{`{}`, `{}`}
	got := scopedBan(t, "src/**", "export default [{ rules: {} }];\n", none, none)
	if len(got.Missing) != 1 {
		t.Errorf("missing %+v, lines %q, unseen %+v", got.Missing, linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareNamesAScopedBanTurnedOffInItsFolder: the print of a folder the config names lies in the scope, and shows
// the rule off there.
func TestCompareNamesAScopedBanTurnedOffInItsFolder(t *testing.T) {
	none := []string{`{}`, `{}`}
	off := `{"no-restricted-syntax":[0]}`
	config := "export default [...preset, { files: [\"src/**\"], rules: { \"no-restricted-syntax\": \"off\" } }];\n"
	got := scopedBan(t, "src/**", "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\n"+config, none, none, off, off)
	if len(got.Lines) != 1 || got.Lines[0].Verdict != verdictWeaker || !slices.Equal(got.Lines[0].Folders, []string{"src"}) || len(got.Missing) != 0 {
		t.Errorf("missing %+v, lines %q, unseen %+v", got.Missing, linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareNamesABanTakenByAnotherList: the print of a file in the ban's scope has the rule on with another list, so
// the ban is not there: weaker, not unseen.
func TestCompareNamesABanTakenByAnotherList(t *testing.T) {
	const other = `{"no-restricted-syntax":[2,{"selector":"DebuggerStatement"}]}`
	got := scopedBan(t, "**/*.ts", "export default [{ rules: {} }];\n", []string{other, other}, nil)
	if len(got.Lines) == 0 || got.Lines[0].Verdict != verdictWeaker || len(got.Unseen) != 0 {
		t.Errorf("missing %+v, lines %q, unseen %+v", got.Missing, linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareLeavesAnUntouchedDefaultOfAScopeNoProbeIsIn: ESLint prints a rule's defaults beside what was set, and the
// placed file's print of the folder holds the same ones: no line, and none where that print is not there to tell.
func TestCompareLeavesAnUntouchedDefaultOfAScopeNoProbeIsIn(t *testing.T) {
	console := wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}
	none, held := []string{`{}`, `{}`}, []string{`{"no-console":[2,{"allow":[]}]}`}
	config := takesOurs + "// { files: [\"src/**\"] }\n"
	for name, placed := range map[string][]string{"with the placed print": held, "without": nil} {
		got := scopedEntry(t, "src/**", console, config, none, none, held, placed)
		if len(got.Lines) != 0 || len(got.Missing) != 0 || len(got.Unseen) != 1 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
	other := []string{`{"no-console":[2,{"allow":["log"]}]}`}
	got := scopedEntry(t, "src/**", console, config, none, none, other, held)
	if len(got.Lines) != 1 || got.Lines[0].Verdict != verdictWeaker {
		t.Errorf("another option: lines %q, unseen %+v", linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareNamesARuleTurnedOffForTheWholeProject: the config names no folder, and the built file's scope was printed
// for it: off there is weaker there.
func TestCompareNamesARuleTurnedOffForTheWholeProject(t *testing.T) {
	debugger := wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"dbg"}}
	for name, c := range map[string]struct {
		entry                  wire.PresetEntry
		root, src, placedInSrc []string
	}{
		"off in the root's print": {debugger, []string{`{"no-debugger":[0]}`, `{"no-debugger":[0]}`}, []string{`{"no-debugger":[0]}`}, []string{`{"no-debugger":[2]}`}},
		"off for one kind of file": {theBan(), []string{`{}`, `{}`}, []string{`{"no-restricted-syntax":[0]}`},
			[]string{`{"no-restricted-syntax":[2,{"selector":"ForInStatement","message":"no in"}]}`}},
	} {
		got := scopedEntry(t, "src/**", c.entry, takesOurs, c.root, []string{`{}`, `{}`}, c.src, c.placedInSrc)
		if len(got.Lines) != 1 || got.Lines[0].Verdict != verdictWeaker || !slices.Equal(got.Lines[0].Folders, []string{"src"}) || len(got.Missing) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}

// TestCompareSaysNothingWhereTheBuiltBanStandsInItsFolder: the config takes the built file and adds nothing, and the
// folder's prints hold the ban: no line, and not missing.
func TestCompareSaysNothingWhereTheBuiltBanStandsInItsFolder(t *testing.T) {
	none := []string{`{}`, `{}`}
	held := []string{`{"no-restricted-syntax":[2,{"selector":"ForInStatement","message":"no in"}]}`}
	got := scopedEntry(t, "src/**", theBan(), takesOurs, none, none, held, held)
	if len(got.Lines) != 0 || len(got.Missing) != 0 || len(got.Unseen) != 1 {
		t.Errorf("missing %+v, lines %q, unseen %+v", got.Missing, linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareHoldsAFolderToWhatTheReleaseDoesThere: where the placed file's own print of a folder has the rule off or
// looser, as a skip or a second entry writes it, that is no finding; what the config loosens further still is.
func TestCompareHoldsAFolderToWhatTheReleaseDoesThere(t *testing.T) {
	debugger := wire.PresetEntry{Key: "no-debugger", Target: "source", Severity: wire.SeverityError, Rules: []string{"dbg"}}
	lines := wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"ml"}, Options: wire.Value(`{"max":300}`)}
	off, none := []string{`{"no-debugger":[0]}`}, []string{`{}`, `{}`}
	wide, wider := []string{`{"max-lines":[2,{"max":500}]}`}, []string{`{"max-lines":[2,{"max":800}]}`}
	for name, c := range map[string]struct {
		entry           wire.PresetEntry
		printed, placed []string
		weaker          int
	}{
		"skipped":      {debugger, off, off, 0},
		"looser":       {lines, wide, wide, 0},
		"looser still": {lines, wider, wide, 1},
	} {
		got := scopedEntry(t, "src/**", c.entry, takesOurs, none, none, c.printed, c.placed)
		if len(got.Lines) != c.weaker || len(got.Missing) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
	// the same in a folder the config names, of a rule the root's probes are in
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	on := []string{`{"no-debugger":[2]}`, `{"no-debugger":[2]}`}
	got := scopedEntry(t, "**", debugger, named, on, on, off, off)
	if len(got.Lines) != 1 || got.Lines[0].Verdict != verdictCovered {
		t.Errorf("skipped, in a named folder: lines %q, unseen %+v", linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareJudgesAFolderByThePrintsInTheScope: a rule for TypeScript alone is not judged by the JavaScript print.
func TestCompareJudgesAFolderByThePrintsInTheScope(t *testing.T) {
	console := wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}
	none, on, off := []string{`{}`, `{}`}, `{"no-console":[2]}`, `{"no-console":[0]}`
	for name, c := range map[string]struct {
		printed []string
		weaker  int
	}{
		"JavaScript off": {[]string{off, on}, 0},
		"TypeScript off": {[]string{on, off}, 1},
	} {
		got := scopedEntry(t, "src/**/*.ts", console, takesOurs, none, none, c.printed, []string{on, on})
		if len(got.Lines) != c.weaker || len(got.Missing) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}

// weakerOf are the lines of got that say a folder or the package holds less than ours.
func weakerOf(got compareResponse) int {
	n := 0
	for _, line := range got.Lines {
		if line.Verdict == verdictWeaker {
			n++
		}
	}
	return n
}

// TestCompareJudgesATypedRuleByTheTypeScriptPrint: build writes such a rule on TypeScript files alone, so the
// JavaScript print never holds it and says nothing of it.
func TestCompareJudgesATypedRuleByTheTypeScriptPrint(t *testing.T) {
	typed, alone := scopeMark+"typescript-eslint/no-floating-promises", scopeMark+"typescript-eslint/no-require-imports"
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	for _, key := range []string{typed, alone} {
		entry := wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}}
		on, off, none := `{"`+key+`":[2]}`, `{"`+key+`":[0]}`, `{}`
		for name, c := range map[string]struct {
			scope, config     string
			root, src, placed string
			weaker            int
		}{
			"off in a named folder":   {"**", named, on, off, on, 1},
			"on in a named folder":    {"**", named, on, on, on, 0},
			"off in the scope":        {"src/**", takesOurs, none, off, on, 1},
			"on in the scope":         {"src/**", takesOurs, none, on, on, 0},
			"skipped by the release":  {"src/**", takesOurs, none, off, off, 0},
			"skipped, in a named one": {"**", named, on, off, off, 0},
		} {
			got := scopedEntry(t, c.scope, entry, c.config, []string{none, c.root}, []string{none, c.root}, []string{none, c.src}, []string{none, c.placed})
			if weakerOf(got) != c.weaker || len(got.Missing) != 0 {
				t.Errorf("%s, %s: missing %+v, lines %q, unseen %+v", key, name, got.Missing, linesOf(got.Lines), got.Unseen)
			}
		}
	}
}

// TestCompareLeavesOutAPrintOutsideTheScope: in a named folder and in the package too.
func TestCompareLeavesOutAPrintOutsideTheScope(t *testing.T) {
	console := wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	on, off := `{"no-console":[2]}`, `{"no-console":[0]}`
	both, js := []string{on, on}, []string{off, on}
	for name, c := range map[string]struct {
		root, placed, src []string
	}{
		"in a named folder":            {both, both, js},
		"in the package":               {js, both, both},
		"in the placed file's package": {both, js, both},
	} {
		got := scopedEntry(t, "**/*.ts", console, named, c.root, c.placed, c.src, both)
		if weakerOf(got) != 0 || len(got.Missing) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}

// TestCompareTakesTheSeverityTheReleaseHasThere: a rule the placed file has at warn in a folder is no looseness.
func TestCompareTakesTheSeverityTheReleaseHasThere(t *testing.T) {
	lines := wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"ml"}, Options: wire.Value(`{"max":300}`)}
	warn, none := []string{`{"max-lines":[1,{"max":300}]}`}, []string{`{}`, `{}`}
	got := scopedEntry(t, "src/**", lines, takesOurs, none, none, warn, warn)
	if weakerOf(got) != 0 || len(got.Missing) != 0 {
		t.Errorf("missing %+v, lines %q, unseen %+v", got.Missing, linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareReadsEachPrintOnce: a print is a whole config, and a call has a time limit.
func TestCompareReadsEachPrintOnce(t *testing.T) {
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	reads := func(entries int) int64 {
		var ours []packageEntry
		var rules []string
		for i := range entries {
			key := "rule-" + strconv.Itoa(i)
			scope := []string{"**", "src/**", "**/*.ts"}[i%3]
			ours = append(ours, packageEntry{Files: []string{scope}, PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{key}}})
			rules = append(rules, `"`+key+`":[2]`)
		}
		print := `{"rules":{` + strings.Join(rules, ",") + `}}`
		ran := func() map[string][]wire.Result {
			out := map[string][]wire.Result{}
			for _, dir := range []string{"", "src"} {
				for range probes {
					zero := 0
					out[dir] = append(out[dir], wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(print)}})
				}
			}
			return out
		}
		p, err := declarative.New(adapter)
		if err != nil {
			t.Fatal(err)
		}
		before := printReads.Load()
		Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(named)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    []packageEntries{{Entries: ours}},
			Printed:     ran(),
			Placed:      ran(),
		})
		return printReads.Load() - before
	}
	// two folders, each printed for both probes, by the project and by the placed file
	if few, many := reads(3), reads(30); few != 8 || many != 8 {
		t.Errorf("3 entries read %d prints and 30 read %d, want 8 and 8", few, many)
	}
}

// TestCompareOwesNothingWhereTheEntryIsNot: a folder the entry leaves out, and a kind of file outside its scope.
func TestCompareOwesNothingWhereTheEntryIsNot(t *testing.T) {
	lines := wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"ml"}, Options: wire.Value(`{"max":300}`)}
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	on, wide, none := `{"max-lines":[2,{"max":300}]}`, `{"max-lines":[2,{"max":800}]}`, `{}`
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	ran := func(prints ...string) []wire.Result {
		var out []wire.Result
		for _, r := range prints {
			zero := 0
			out = append(out, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + r + `}`)}})
		}
		return out
	}
	got := Eslint{p}.compare(compareRequest{
		ToolVersion: "10.16.0",
		Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(named)}}},
		Own:         []wire.File{{Path: "eslint.config.mjs"}},
		Packages:    []packageEntries{{Entries: []packageEntry{{Files: []string{"**"}, Exempt: []string{"src/**"}, PresetEntry: lines}}}},
		Printed:     map[string][]wire.Result{"": ran(on, on), "src": ran(none, none)},
		Placed:      map[string][]wire.Result{"": ran(on, on), "src": ran(none, none)},
	})
	if weakerOf(got) != 0 {
		t.Errorf("exempt folder: lines %q, unseen %+v", linesOf(got.Lines), got.Unseen)
	}
	both := []string{on, on}
	got = scopedEntry(t, "**/*.ts", lines, takesOurs, []string{wide, on}, both, nil, nil)
	if weakerOf(got) != 0 {
		t.Errorf("JavaScript print of a TypeScript entry: lines %q, unseen %+v", linesOf(got.Lines), got.Unseen)
	}
}

// TestCompareSaysUnseenWhereOnlyAFoldersOwnFilesAreLeftOut: an entry that holds below a folder and not in the files
// right in it has no print there that could show it. Where nothing below the folder is in its scope, nothing is owed.
func TestCompareSaysUnseenWhereOnlyAFoldersOwnFilesAreLeftOut(t *testing.T) {
	lines := wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"ml"}, Options: wire.Value(`{"max":300}`)}
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	on, off := []string{`{"max-lines":[2,{"max":300}]}`, `{"max-lines":[2,{"max":300}]}`}, []string{`{"max-lines":[0]}`, `{"max-lines":[0]}`}
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	ran := func(prints []string) []wire.Result {
		var out []wire.Result
		for _, r := range prints {
			zero := 0
			out = append(out, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + r + `}`)}})
		}
		return out
	}
	for name, c := range map[string]struct {
		files, exempt []string
		unseen        int
	}{
		"its own files exempt":    {[]string{"**"}, []string{"src/*"}, 1},
		"reached by a pattern":    {[]string{"*.js", "*.ts", "src/*/**"}, nil, 1},
		"reached by braces":       {[]string{"*.js", "*.ts", "{src,lib}/*/**"}, nil, 1},
		"all below exempt":        {[]string{"**"}, []string{"src/**"}, 0},
		"all below exempt, deep":  {[]string{"**"}, []string{"**/src/**/*"}, 0},
		"scoped to the root":      {[]string{"*.js", "*.ts"}, nil, 0},
		"scoped to another place": {[]string{"*.js", "*.ts", "lib/**"}, nil, 0},
	} {
		got := Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(named)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    []packageEntries{{Entries: []packageEntry{{Files: c.files, Exempt: c.exempt, PresetEntry: lines}}}},
			Printed:     map[string][]wire.Result{"": ran(on), "src": ran(off)},
			Placed:      map[string][]wire.Result{"": ran(on), "src": ran(off)},
		})
		if len(got.Unseen) != c.unseen || len(got.Missing) != 0 || weakerOf(got) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}

// TestCompareGoesThroughTheBansOnceAFolder: a ban is looked up in a folder's prints once, however many entries ask
// about that folder, since a call has a time limit.
func TestCompareGoesThroughTheBansOnceAFolder(t *testing.T) {
	named := "import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\nexport default [...preset, { files: [\"src/**\"], rules: {} }];\n"
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	reads := func(others int) int64 {
		ban := theBan()
		ours := []packageEntry{{Files: []string{"**"}, PresetEntry: ban}}
		for i := range others {
			key := "rule-" + strconv.Itoa(i)
			ours = append(ours, packageEntry{Files: []string{"**/*.ts"}, PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{key}}})
		}
		// the JavaScript print holds the ban with our mark, the TypeScript one without it
		marked := `{"rules":{"no-restricted-syntax":[2,{"selector":"ForInStatement","message":"[in/in] no in"}]}}`
		plain := `{"rules":{"no-restricted-syntax":[2,{"selector":"ForInStatement","message":"no in"}]}}`
		ran := func() map[string][]wire.Result {
			out := map[string][]wire.Result{}
			for _, dir := range []string{"", "src"} {
				for _, print := range []string{marked, plain} {
					zero := 0
					out[dir] = append(out[dir], wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(print)}})
				}
			}
			return out
		}
		before := itemReads.Load()
		Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(named)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    []packageEntries{{Entries: ours}},
			Printed:     ran(),
		})
		return itemReads.Load() - before
	}
	if few, many := reads(1), reads(30); few == 0 || many != few {
		t.Errorf("one other entry read a rule's list %d times and 30 read it %d times", few, many)
	}
}

// TestCompareSaysUnseenWhereOneKindOfFileIsLeftOutButHeldBelow: the print of the kind left out is not the entry's, and
// the other print says nothing of the files of that kind further down, which the entry holds.
func TestCompareSaysUnseenWhereOneKindOfFileIsLeftOutButHeldBelow(t *testing.T) {
	lines := wire.PresetEntry{Key: "max-lines", Target: "source", Severity: wire.SeverityError, Rules: []string{"ml"}, Options: wire.Value(`{"max":300}`)}
	typed := wire.PresetEntry{Key: scopeMark + "typescript-eslint/no-floating-promises", Target: "source", Severity: wire.SeverityError, Rules: []string{"p"}}
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		entry         wire.PresetEntry
		files, exempt []string
		dir           string // the folder the config names, "" for none
		off           int    // the probe whose print has the rule off where the config turns it off
		unseen        int
	}{
		"JavaScript exempt in a folder":        {lines, []string{"**"}, []string{"src/*.js"}, "src", 0, 1},
		"TypeScript exempt in a folder":        {lines, []string{"**"}, []string{"src/*.ts"}, "src", 1, 1},
		"JavaScript exempt at the root":        {lines, []string{"**"}, []string{"*.js"}, "", 0, 1},
		"TypeScript exempt at the root":        {lines, []string{"**"}, []string{"*.ts"}, "", 1, 1},
		"a ban":                                {theBan(), []string{"**"}, []string{"src/*.js"}, "src", 0, 1},
		"scoped to TypeScript":                 {lines, []string{"**/*.ts"}, nil, "src", 0, 0},
		"scoped to TypeScript, braces":         {lines, []string{"**/*.{ts,tsx}"}, nil, "", 0, 0},
		"all JavaScript exempt":                {lines, []string{"**"}, []string{"**/*.js"}, "src", 0, 0},
		"all JavaScript below exempt":          {lines, []string{"**"}, []string{"src/**/*.js"}, "src", 0, 0},
		"a rule that needs types, some exempt": {typed, []string{"**"}, []string{"src/*.js"}, "src", 0, 0},
	} {
		key, value := c.entry.Key, `[2,{"max":300}]`
		if _, _, ban := splitBan(key); ban {
			key, value = "no-restricted-syntax", `[2,{"selector":"ForInStatement","message":"[in/in] no in"}]`
		}
		ran := func(off int) []wire.Result {
			var out []wire.Result
			for i := range probes {
				set := value
				if i == off {
					set = `[0]`
				}
				zero := 0
				out = append(out, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":{"` + key + `":` + set + `}}`)}})
			}
			return out
		}
		config := takesOurs
		printed, placed := map[string][]wire.Result{"": ran(-1)}, map[string][]wire.Result{"": ran(-1)}
		if c.dir == "" {
			printed[""] = ran(c.off)
		} else {
			config += "// { files: [\"src/**\"] }\n"
			printed[c.dir], placed[c.dir] = ran(c.off), ran(-1)
		}
		got := Eslint{p}.compare(compareRequest{
			ToolVersion: "10.16.0",
			Config:      []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}},
			Own:         []wire.File{{Path: "eslint.config.mjs"}},
			Packages:    []packageEntries{{Entries: []packageEntry{{Files: c.files, Exempt: c.exempt, PresetEntry: c.entry}}}},
			Printed:     printed,
			Placed:      placed,
		})
		covered := slices.ContainsFunc(got.Lines, func(l comparedLine) bool { return l.Verdict == verdictCovered })
		if len(got.Unseen) != c.unseen || c.unseen > 0 && covered || weakerOf(got) != 0 {
			t.Errorf("%s: missing %+v, lines %q, unseen %+v", name, got.Missing, linesOf(got.Lines), got.Unseen)
		}
	}
}
