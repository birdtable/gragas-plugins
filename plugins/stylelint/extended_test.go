package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestExtendedOverrides: an object under `extends` with overrides of its own, at any depth, ends the run as not run.
func TestExtendedOverrides(t *testing.T) {
	for member, config := range map[string][]wire.Config{
		"extends.overrides":           conf(".stylelintrc.json", `{"extends":{"overrides":[{"files":["*.scss"],"rules":{"color-no-hex":true}}]},"rules":{}}`),
		"extends.0.extends.overrides": conf(".stylelintrc.yaml", "extends:\n  - extends:\n      overrides: []\nrules: {}\n"),
	} {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", ""), ran(0, "", control, "")), Fixtures: []string{sheet}})
		if err != nil {
			t.Fatal(err)
		}
		if got.Ran || !strings.Contains(got.Why, member) {
			t.Errorf("%s: ran %v, %q", member, got.Ran, got.Why)
		}
	}
}

// TestPackagePrints: a config that names a package under `extends` is printed for each fixture too, and a print that
// differs from the probe's ends the run as not run, naming the file.
func TestPackagePrints(t *testing.T) {
	config := conf(".stylelintrc.json", `{"extends":"shared","rules":{}}`)
	sheets := []string{"a.css", "b.scss"}
	plain := ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")
	other := ran(0, `{"rules":{"color-no-hex":null}}`, "", "")
	plan := func(round int, fixtures []string, have ...wire.Result) wire.PlanResponse {
		got, err := Stylelint{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "source", Fixtures: fixtures, Round: round})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := plan(1, sheets, plain); got.Final || len(got.Steps) != 2 || got.Steps[1].Run.Argv[1] != "{scratch}/b.scss" {
		t.Errorf("round 1 does not print each fixture: %+v", got)
	}
	if got := plan(2, sheets, plain, plain, plain); !got.Final || len(got.Steps) != 1 {
		t.Errorf("equal prints give no run: %+v", got)
	}
	if got := plan(2, sheets, plain, plain, other); !got.Final || len(got.Steps) != 0 {
		t.Errorf("a print that differs gives a run: %+v", got)
	}
	found := func(fixtures []string, have ...wire.Result) wire.FindingsResponse {
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, have...), Fixtures: fixtures})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := found(sheets, plain, plain, other); got.Ran || !strings.Contains(got.Why, "b.scss") {
		t.Errorf("a print that differs: ran %v, %q", got.Ran, got.Why)
	}
	if got := found(sheets[:1], plain, ran(0, "", control, "")); got.Ran {
		t.Error("a run with no print of the fixture reads as checked")
	}
	if got := found(sheets[:1], plain, plain, ran(0, "", control, "")); !got.Ran {
		t.Errorf("equal prints: %s", got.Why)
	}
	var many []string
	for i := range 17 {
		many = append(many, fmt.Sprintf("%d.css", i))
	}
	if got := plan(1, many, plain); !got.Final || len(got.Steps) != 0 {
		t.Errorf("17 fixtures: %+v", got)
	}
	if got := found(many, plain); got.Ran || !strings.Contains(got.Why, "16") {
		t.Errorf("17 fixtures: ran %v, %q", got.Ran, got.Why)
	}
}

// TestMarkedPrint: the wrapper's mark asks for the fixtures' prints and is not given back to Stylelint.
func TestMarkedPrint(t *testing.T) {
	config := conf("stylelint.config.mjs", "export default {};\n")
	marked := ran(0, `{"gragasPackaged":true,"rules":{}}`, "", "")
	if why := unchecked(&marked, config, "/scratch"); why != "" {
		t.Fatalf("a marked print: %q", why)
	}
	req := wire.PlanRequest{Gathered: gathered(config, marked), For: wire.ForRun, Target: "source", Fixtures: []string{sheet}, Round: 1}
	got, err := Stylelint{}.Plan(req)
	if err != nil || got.Final || len(got.Steps) != 1 {
		t.Fatalf("round 1: %v %+v", err, got)
	}
	// The wrapper of round 0 is still there, and gragas places a file only where none is.
	if placed := got.Steps[0].Run.Place; len(placed) != 0 {
		t.Errorf("round 1 places %d files again", len(placed))
	}
	req.Round, req.Have = 2, append(req.Have, marked)
	got, err = Stylelint{}.Plan(req)
	if err != nil || len(got.Steps) != 1 {
		t.Fatalf("round 2: %v %+v", err, got)
	}
	if placed := string(got.Steps[0].Run.Place[0].Data.Data); strings.Contains(placed, packaged) {
		t.Errorf("the mark is placed: %s", placed)
	}
}

// TestEntriesExtended: `entries` refuses an object under `extends` with overrides of its own, as a run does.
func TestEntriesExtended(t *testing.T) {
	for name, text := range map[string]string{
		".stylelintrc.json": `{"rules":{"color-no-hex":true},"extends":[{"overrides":[{"files":["src/**"],"rules":{"color-no-hex":null}}]}]}`,
		".stylelintrc.yaml": "rules:\n  color-no-hex: true\nextends:\n  - overrides: []\n",
	} {
		_, err := Stylelint{}.Entries(wire.EntriesRequest{Gathered: gathered(conf(name, text), ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")), Target: "source"})
		if err == nil || !strings.Contains(err.Error(), "extends.0.overrides") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestExtendedUnread: under `extends`, what the walk cannot read ends the run as not run, naming the member.
func TestExtendedUnread(t *testing.T) {
	config := conf(".stylelintrc.yaml", "extends:\n  - 1: x\n    overrides: []\nrules: {}\n")
	got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", ""), ran(0, "", control, "")), Fixtures: []string{sheet}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Ran || !strings.Contains(got.Why, "extends.0") {
		t.Errorf("ran %v, %q", got.Ran, got.Why)
	}
}

// TestWrapperNamesInnerList: a JavaScript config is walked by the wrapper alone, and a list inside a list under
// `extends` is one it cannot read. A recorded call shows the wrapper naming it in a run.
func TestWrapperNamesInnerList(t *testing.T) {
	text := string(printing("stylelint.config.mjs").Place[1].Data.Data)
	if !strings.Contains(text, "if (Array.isArray(one)) found.push(here);") {
		t.Errorf("the wrapper passes over a list inside a list:\n%s", text)
	}
}

// TestWordExtends: a JavaScript config whose text says `extends` is printed for each file, with or without the mark.
func TestWordExtends(t *testing.T) {
	config := conf("stylelint.config.mjs", "export default { extends: \"shared\" };\n")
	got, err := Stylelint{}.Plan(wire.PlanRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", "")), For: wire.ForRun, Target: "source", Fixtures: []string{sheet}, Round: 1})
	if err != nil || got.Final || len(got.Steps) != 1 {
		t.Errorf("no print of the file: %v %+v", err, got)
	}
}

// TestWordExtendsAlone: in a JavaScript config the word counts where it can be the key, not in a comment or a plain
// text. A config that names no package runs over more files than can be printed one by one; one that does not, or that
// cannot be told apart, is not run.
func TestWordExtendsAlone(t *testing.T) {
	var many []string
	for i := range mostPrints + 1 {
		many = append(many, fmt.Sprintf("%d.css", i))
	}
	planned := func(text string) wire.PlanResponse {
		config := conf("stylelint.config.mjs", text)
		got, err := Stylelint{}.Plan(wire.PlanRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", "")), For: wire.ForRun, Target: "source", Fixtures: many, Round: 1})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	found := func(text string) wire.FindingsResponse {
		config := conf("stylelint.config.mjs", text)
		got, err := Stylelint{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(0, `{"rules":{}}`, "", ""), ran(0, "", control, "")), Fixtures: many})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for name, text := range map[string]string{
		"a line comment":  "// nothing extends this\nexport default { rules: {} };\n",
		"a block comment": "/* it's a base that\n   nothing extends */\nexport default { rules: {} };\n",
		"a text":          "export default { rules: {}, note: \"nothing extends this\" };\n",
		"another quote":   "export default { rules: {}, note: 'say \"extends\"' };\n",
	} {
		if got := planned(text); !got.Final || len(got.Steps) != 1 {
			t.Errorf("%s: no run over %d files: %+v", name, len(many), got)
		}
	}
	for name, text := range map[string]string{
		"a bare key":             "export default { extends: \"shared\" };\n",
		"in a text of JSON":      "export default JSON.parse('{\"extends\": \"shared\"}');\n",
		"after an HTML comment":  "export default {\n<!-- /*\n  extends: \"shared\",\n<!-- */\n};\n",
		"a quoted key":           "export default { \"extends\": \"shared\" };\n",
		"a single quoted key":    "export default { 'extends': 'shared' };\n",
		"a computed key":         "export default { [`extends`]: \"shared\" };\n",
		"beside a comment":       "// nothing extends this\nexport default { extends: \"shared\" };\n",
		"after a comment's mark": "export default { a: \"//\", extends: \"shared\" };\n",
		"after an opening mark":  "export default { a: \"/*\", extends: \"shared\", b: \"*/\" };\n",
		"a shorthand":            "const extends = [];\nexport default { extends };\n",
		"a member set later":     "const c = {};\nc.extends = \"shared\";\nexport default c;\n",
		"after a pattern":        "// nothing extends this\nexport default { rules: { \"selector-class-pattern\": /'/ } };\n",
		"in a built text":        "export default { note: `${1} extends` };\n",
		"after two dollar signs": "export default { note: `$${1} extends` };\n",
		"a text left open":       "// nothing extends this\nexport default { note: 'open\n };\n",
		"a comment left open":    "export default {};\n/* nothing extends this",
	} {
		if got := found(text); got.Ran || !strings.Contains(got.Why, "16") {
			t.Errorf("%s: ran %v, %q", name, got.Ran, got.Why)
		}
	}
}
