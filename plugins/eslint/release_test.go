package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// printOfRelease is a print of typescript-eslint at this release with these rules, each as ESLint writes a rule.
func printOfRelease(release, rules string) string {
	return `{"plugins":["@","` + scopeMark + `typescript-eslint:` + scopeMark + `typescript-eslint/eslint-plugin@` + release +
		`"],"rules":{` + rules + `}}`
}

// TestARuleTheTableDoesNotKnowIsNeverEqual: a typescript-eslint rule of a newer release is not read as typed, so the
// weaker of the two prints shows, and a rule that is on says which release is installed and which the table was made
// from. A rule the table knows says neither.
func TestARuleTheTableDoesNotKnowIsNeverEqual(t *testing.T) {
	unknown := `"` + scopeMark + `typescript-eslint/a-rule-of-tomorrow"`
	known := `"` + scopeMark + `typescript-eslint/no-array-constructor"`
	on := printOfRelease("8.99.0", unknown+":[2],"+known+":[2]")
	off := printOfRelease("8.99.0", unknown+":[0],"+known+":[2]")

	got := readOf(t, "export default [];", on, on)
	for _, want := range []string{"8.99.0", tableRelease, uncheckedRelease} {
		if strings.Count(got, want) != 1 {
			t.Errorf("want %s once, at the unknown rule alone: %s", want, got)
		}
	}
	if got := readOf(t, "export default [];", off, on); !strings.Contains(got, `{"key":`+unknown+`,"on":false`) {
		t.Errorf("off for JavaScript files does not show: %s", got)
	}
	if got := readOf(t, "export default [];", printOfRelease("8.74.0", known+":[2]"), printOfRelease("8.74.0", known+":[2]")); strings.Contains(got, uncheckedRelease) {
		t.Errorf("a rule the table knows is marked: %s", got)
	}
}

// TestANewerMajorDoesNotRun: a print of a newer major of typescript-eslint is not read, and the answer names both.
func TestANewerMajorDoesNotRun(t *testing.T) {
	print := printOfRelease("9.0.0", `"no-var":[2]`)
	got := readOf(t, "export default [];", print, print)
	for _, want := range []string{`"code":"unreadable"`, "9.0.0", tableRelease} {
		if !strings.Contains(got, want) {
			t.Errorf("want %s: %s", want, got)
		}
	}
}

// TestTheOtherThreeTables: a rule that vitest, tanstack or @eslint-react's table does not know is marked, a newer major
// of one that states its release does not run, and @eslint-react at another release with a React below 19 is marked at a
// rule it does not list. A plugin that states no release is marked at an unknown rule with the table's alone.
func TestTheOtherThreeTables(t *testing.T) {
	react := scopeMark + "eslint-react"
	listing := func(plugin, rule, react string) string {
		return `{"plugins":["@","` + plugin + `"],"settings":{"react-x":{"version":"` + react + `"}},"rules":{"` + rule + `":[2]}}`
	}
	for name, c := range map[string]struct {
		print     string
		want, not []string
	}{
		"vitest unknown":     {listing("vitest:vitest@1.9.0", "vitest/of-tomorrow", "19.0.0"), []string{`"release.table":"1.6.28"`, `"release.installed":"1.9.0"`}, nil},
		"tanstack unknown":   {listing(scopeMark+"tanstack/query", scopeMark+"tanstack/query/of-tomorrow", "19.0.0"), []string{`"release.table":"5.108.6"`}, []string{uncheckedRelease}},
		"react unknown":      {listing(react+":p@5.30.0", react+"/x-of-tomorrow", "19.0.0"), []string{`"release.installed":"5.30.0"`}, nil},
		"react below 19":     {listing(react+":p@5.30.0", react+"/no-array-index-key", "18.2.0"), []string{`"release.installed":"5.30.0"`}, nil},
		"react at 19":        {listing(react+":p@5.30.0", react+"/no-array-index-key", "19.0.0"), nil, []string{uncheckedRelease}},
		"react at its table": {listing(react+":p@5.28.8", react+"/dom-no-render", "18.2.0"), nil, []string{uncheckedRelease, tableReleaseKey}},
		"vitest major":       {listing("vitest:vitest@2.0.0", "vitest/valid-title", "19.0.0"), []string{`"code":"unreadable"`, "2.0.0", "1.6.28"}, nil},
		"react major":        {listing(react+":p@6.0.0", react+"/no-array-index-key", "19.0.0"), []string{`"code":"unreadable"`, "6.0.0", "5.28.8"}, nil},
	} {
		got := readOf(t, "export default [];", c.print, c.print)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: want %s: %s", name, want, got)
			}
		}
		for _, not := range c.not {
			if strings.Contains(got, not) {
				t.Errorf("%s: want no %s: %s", name, not, got)
			}
		}
	}
}

// TestANewerMajorInAnyPrintDoesNotRun: the print that states the newer major is judged, whatever the others state.
func TestANewerMajorInAnyPrintDoesNotRun(t *testing.T) {
	newer, older := printOfRelease("9.0.0", `"no-var":[2]`), printOfRelease("8.74.0", `"no-var":[2]`)
	for name, c := range map[string]struct {
		config, at string
		prints     []string
	}{
		"the JavaScript print": {"export default [];", "/have/0/stdout", []string{newer, older}},
		"react-x a text":       {"export default [];", "/have/0/stdout", []string{`{"settings":{"react-x":"19.0.0"},` + newer[1:], older}},
		"a folder's print":     {`export default [{files: ["src/**"]}]`, "/have/3/stdout", []string{older, older, older, newer}},
	} {
		got := readOf(t, c.config, c.prints...)
		for _, want := range []string{`"code":"unreadable"`, c.at, "9.0.0"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: want %s: %s", name, want, got)
			}
		}
	}
}

// TestThePresetRefusesAReadsReleases: the releases a read tells are no option of a rule.
func TestThePresetRefusesAReadsReleases(t *testing.T) {
	for _, member := range []string{tableReleaseKey, uncheckedRelease} {
		err := refuseNoPlace([]wire.PresetEntry{{Key: "no-var", Rules: []string{"r"}, Target: "source", Severity: wire.SeverityError, Options: wire.Value(`{"` + member + `":"1.0.0"}`)}})
		if err == nil || !strings.Contains(err.Error(), member) {
			t.Errorf("got %v, want a refusal naming %s", err, member)
		}
	}
}

// TestAnotherReleaseInOnePrintStays: a folder's print at the table's release does not hide the root's other release.
func TestAnotherReleaseInOnePrintStays(t *testing.T) {
	react := scopeMark + "eslint-react"
	print := func(release string) string {
		return `{"plugins":["@","` + react + `:p@` + release + `"],"settings":{"react-x":{"version":"18.2.0"}},"rules":{"` + react + `/no-array-index-key":[2]}}`
	}
	root := print("5.30.0")
	got := readOf(t, `export default [{files: ["src/**"]}]`, root, root, root, print(versionRulesReadAt))
	if want := `"release.installed":"5.30.0"`; !strings.Contains(got, want) {
		t.Errorf("want %s: %s", want, got)
	}
}
