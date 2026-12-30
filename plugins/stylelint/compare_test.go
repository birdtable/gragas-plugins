package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func preset(key, value string, rules ...string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: rules}}
	if value != "" {
		e.Value = wire.Value(value)
	}
	return e
}

// TestCompare: each entry has an answer against what Stylelint printed of the project's config, and so does each rule
// only the project sets. Risk: a project's weaker line reads as covered, or a line has no answer.
func TestCompare(t *testing.T) {
	list := "declaration-property-value-disallowed-list"
	print := `{"rules":{"color-no-hex":[true],"block-no-empty":null,"max-nesting-depth":[3],` +
		`"length-zero-no-unit":[true,{"severity":"warning"}],"number-max-precision":[2],"selector-class-pattern":["^a"],` +
		`"` + list + `":[{"outline":["none","0"],"float":["left"],"color":["red"]},{"message":"m"}]}}`
	entries := []wire.BuildEntry{
		preset("color-no-hex", "", "covered"),
		preset("block-no-empty", "", "off-there"),
		preset("max-nesting-depth", "2", "looser-limit"),
		preset("number-max-precision", "4", "stricter-limit"),
		preset("length-zero-no-unit", "", "warns"),
		preset("selector-class-pattern", `"^b"`, "no-direction"),
		preset(list+":outline", `{"outline":["none"]}`, "more-banned"),
		preset(list+":float", `{"float":["left","right"]}`, "less-banned"),
		preset(list+":margin", `{"margin":["0"]}`, "property-gone"),
	}
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "", Entries: entries}},
		Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(`{"rules":{}}`)}}},
		Results:     []wire.Result{ran(0, print, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, l.Rule+" "+string(l.Verdict))
		if l.Line != 0 || l.File != ".stylelintrc.json" {
			t.Errorf("%s: names %s:%d", l.Rule, l.File, l.Line)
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
	want := []string{
		"covered covered", "looser-limit weaker", "stricter-limit stricter", "warns weaker",
		"no-direction weaker", "more-banned stricter", "less-banned weaker", " extra",
		"off-there missing", "property-gone missing",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// notSeen is everything compare could not say, unread and unseen together.
func notSeen(out wire.CompareResponse) []wire.Unread { return slices.Concat(out.Unread, out.Unseen) }

// TestCompareSaysWhatItCouldNotRead: with no print, and with a second config, the file is named as unread.
func TestCompareSaysWhatItCouldNotRead(t *testing.T) {
	own := func(name string) wire.File { return wire.File{Path: name, Data: wire.Bytes{Data: []byte(rc)}} }
	out, err := Stylelint{}.Compare(wire.CompareRequest{ToolVersion: "18.2.0", Own: []wire.File{own(".stylelintrc.json"), own("stylelint.config.js")}})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Unread) != 2 || len(out.Lines) != 0 || len(out.Missing) != 0 {
		t.Errorf("got %+v", out)
	}
}

// TestCompareCoversNothingSetOtherwise: a rule an override switches off or sets otherwise for some files is not
// covered, and a config that leaves files out is not compared. Risk: a project's weaker line reads as covered.
func TestCompareCoversNothingSetOtherwise(t *testing.T) {
	// overrides are read of a file in the shape of the built one, so these rows take that shape
	name := func(own string) string {
		if strings.HasPrefix(own, "//") {
			return builtName
		}
		return ".stylelintrc.json"
	}
	shaped := func(override string) string {
		return "// mine\nexport default {\n  \"rules\": {\"color-no-hex\": [true]},\n  \"overrides\": [{\"files\": [\"old/**\"], \"rules\": {\"color-no-hex\": " + override + "}}]\n};\n"
	}
	compared := func(own, print string) wire.CompareResponse {
		t.Helper()
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
			Own:         []wire.File{{Path: name(own), Data: wire.Bytes{Data: []byte(own)}}},
			Results:     []wire.Result{ran(0, print, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	const print = `{"rules":{"color-no-hex":[true]}}`
	for name, own := range map[string]string{
		"off in an override":       shaped("null"),
		"at report in an override": shaped(`[true, {"severity": "warning"}]`),
	} {
		out := compared(own, print)
		if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker || out.Lines[0].Looser == nil || !*out.Lines[0].Looser || len(notSeen(out)) != 0 {
			t.Errorf("%s: lines %+v, not seen %+v; want a weaker line", name, out.Lines, notSeen(out))
		}
	}
	left := compared(`{"rules":{"color-no-hex":true},"ignoreFiles":["old/**"]}`, `{"ignoreFiles":["old/**"],"rules":{"color-no-hex":[true]}}`)
	if len(left.Lines) != 0 || len(left.Unread) != 0 || len(left.Unseen) != 1 || !strings.Contains(left.Unseen[0].Why, "ignoreFiles") {
		t.Errorf("files left out: %+v", left)
	}
	same := compared(shaped("[true]"), print)
	if len(notSeen(same)) != 0 || len(same.Lines) != 1 || same.Lines[0].Verdict != wire.VerdictCovered {
		t.Errorf("control: an override that keeps the setting: %+v", same)
	}
}

// TestCompareCoversNothingBehindTheConfig: what a package or an import brings is not in the request, and may switch a
// rule off for some files. Risk: that reads as covered.
func TestCompareCoversNothingBehindTheConfig(t *testing.T) {
	const placed = "./.gragas/presets/stylelint/stylelint.config.mjs"
	for _, c := range []struct {
		name, own string
		covered   bool
	}{
		{".stylelintrc.json", `{"extends":["stylelint-config-shared"]}`, false},
		{".stylelintrc.json", `{"extends":["` + placed + `","stylelint-config-shared"]}`, false},
		{"stylelint.config.js", `module.exports = { extends: ["stylelint-config-shared"] };`, false},
		{"stylelint.config.mjs", `import base from "stylelint-config-shared"; export default { ...base };`, false},
		{"stylelint.config.mjs", `const shared = "stylelint-config-shared"; export default { extends: ["` + placed + `"].concat(shared) };`, false},
		{".stylelintrc.json", `{"extends":["` + placed + `"]}`, true},
		{"stylelint.config.js", `module.exports = { extends: ["` + placed + `"] };`, true},
	} {
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
			Own:         []wire.File{{Path: c.name, Data: wire.Bytes{Data: []byte(c.own)}}},
			Results:     []wire.Result{ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if covered := len(out.Lines) == 1 && len(notSeen(out)) == 0; covered != c.covered || !c.covered && len(out.Unseen) == 0 {
			t.Errorf("%s: lines %+v, not seen %+v; want covered %v", c.own, out.Lines, notSeen(out), c.covered)
		}
	}
}

// TestCompareSaysAKnownDifferenceAsALine: an override that switches a must rule off is a line naming the rule, beside
// a package too, where the unseen row stands with it. A difference with no direction is a line with none.
func TestCompareSaysAKnownDifferenceAsALine(t *testing.T) {
	shaped := func(rule string) string {
		return "// mine\nexport default {\n  \"rules\": {\"color-no-hex\": [true]},\n  \"overrides\": [{\"files\": [\"old/**\"], \"rules\": {\"color-no-hex\": " + rule + "}}]\n};\n"
	}
	for _, c := range []struct {
		name, own, print, want string
		unread                 int
	}{
		{"off", shaped("null"), `{"rules":{"color-no-hex":[true]}}`, `hex weaker true ["old"]`, 0},
		{"off beside files left out", shaped("null"), `{"ignoreFiles":["vendor/**"],"rules":{"color-no-hex":[true]}}`, `hex weaker true ["old"]`, 1},
		{"weaker beside a package", `{"extends":["shared"]}`, `{"rules":{"color-no-hex":[true,{"severity":"warning"}]}}`, `hex weaker true [""]`, 1},
		{"covered beside a package", `{"extends":["shared"]}`, `{"rules":{"color-no-hex":[true]}}`, ``, 1},
		{"no direction", `{"rules":{}}`, `{"rules":{"color-no-hex":["long"]}}`, `hex weaker ? [""]`, 0},
	} {
		name := ".stylelintrc.json"
		if strings.HasPrefix(c.own, "//") {
			name = builtName
		}
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
			Own:         []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(c.own)}}},
			Results:     []wire.Result{ran(0, c.print, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			looser := "?"
			if l.Looser != nil {
				looser = fmt.Sprint(*l.Looser)
			}
			got = append(got, fmt.Sprintf("%s %s %s %q", l.Rule, l.Verdict, looser, l.Folders))
		}
		if strings.Join(got, "; ") != c.want || len(notSeen(out)) != c.unread {
			t.Errorf("%s: lines %q, not seen %+v", c.name, got, notSeen(out))
		}
	}
}

// TestCompareKeepsAKnownDifferenceBesideWhatIsNotRead: a rule known to be off is a line, beside a glob that is not
// read and in the overrides of a JSON or YAML config too.
func TestCompareKeepsAKnownDifferenceBesideWhatIsNotRead(t *testing.T) {
	shaped := func(root string, overrides ...string) string {
		return "// mine\nexport default {\n  \"rules\": {\"color-no-hex\": " + root + "},\n  \"overrides\": [" + strings.Join(overrides, ", ") + "]\n};\n"
	}
	over := func(glob, rule string) string {
		return `{"files": ["` + glob + `"], "rules": {"color-no-hex": ` + rule + `}}`
	}
	const on, warn = `{"rules":{"color-no-hex":[true]}}`, `{"rules":{"color-no-hex":[true,{"severity":"warning"}]}}`
	const old, root = `hex weaker true ["old"]`, `hex weaker true [""]`
	for _, c := range []struct {
		name, file, own, print string
		unread                 int
		want                   string
	}{
		{"off beside a brace", builtName, shaped("[true]", over("old/**", "null"), over("new/{a,b}.css", "[true]")), on, 1, old},
		{"off beside a class", builtName, shaped("[true]", over("old/**", "null"), over("new/[!a].css", "[true]")), on, 1, old},
		{"off under a brace", builtName, shaped("[true]", over("new/{a,b}.css", "null")), on, 1, root},
		{"a warning repeated", builtName, shaped(`[true, {"severity": "warning"}]`, over("**/*.{css,scss}", `[true, {"severity": "warning"}]`)), warn, 1, root},
		{"off in JSON", ".stylelintrc.json", `{"rules":{"color-no-hex":true},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":null}}]}`, on, 0, old},
		{"off in YAML", ".stylelintrc.yaml", "rules:\n  color-no-hex: true\noverrides:\n  - files: old/**\n    rules:\n      color-no-hex: null\n", on, 0, old},
	} {
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
			Own:         []wire.File{{Path: c.file, Data: wire.Bytes{Data: []byte(c.own)}}},
			Results:     []wire.Result{ran(0, c.print, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			looser := "?"
			if l.Looser != nil {
				looser = fmt.Sprint(*l.Looser)
			}
			got = append(got, fmt.Sprintf("%s %s %s %q", l.Rule, l.Verdict, looser, l.Folders))
		}
		if strings.Join(got, "; ") != c.want || len(notSeen(out)) != c.unread {
			t.Errorf("%s: lines %q, not seen %+v", c.name, got, notSeen(out))
		}
	}
}

// TestCompareTakesTheRootsRulesFromTheFile: the probe's print holds what an override sets for it, so a rule the
// override alone sets is not held in every file.
func TestCompareTakesTheRootsRulesFromTheFile(t *testing.T) {
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
		Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(`{"rules":{},"overrides":[{"files":["**/*.css"],"rules":{"color-no-hex":true}}]}`)}}},
		Results:     []wire.Result{ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Lines) != 0 || len(out.Missing) != 1 {
		t.Errorf("lines %+v, missing %+v", out.Lines, out.Missing)
	}
}

// TestCompareTheReadersOverrideInputs: what the file says of a rule outside an override is what is compared, with the
// root's defaultSeverity, and an override's line stands against ours.
func TestCompareTheReadersOverrideInputs(t *testing.T) {
	ask := func(text, print string, entry wire.BuildEntry) wire.CompareResponse {
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry}}},
			Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(text)}}},
			Results:     []wire.Result{ran(0, print, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	hex := preset("color-no-hex", "", "hex")
	on := `{"rules":{"color-no-hex":[true]}}`
	over := `"overrides":[{"files":["*.css"],"rules":{"color-no-hex":true}}]`
	for _, root := range []string{
		`"extends":[],"rules":{},`,
		`"extends":"./x.json","rules":{"color-no-hex":null},`,
		`"extends":["./x.json"],"rules":{"color-no-hex":[true,{"severity":"warning"}]},`,
	} {
		out := ask("{"+root+over+"}", on, hex)
		if slices.ContainsFunc(out.Lines, func(l wire.CompareLine) bool { return l.Verdict == wire.VerdictCovered }) || len(out.Lines)+len(notSeen(out))+len(out.Missing) == 0 {
			t.Errorf("%s: lines %+v, not seen %+v", root, out.Lines, notSeen(out))
		}
	}
	lines := func(rootLevel, overrideLevel string) []wire.CompareLine {
		return ask(`{"rules":{"color-no-hex":[true,{"severity":"`+rootLevel+`"}]},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":[true,{"severity":"`+overrideLevel+`"}]}}]}`, on, hex).Lines
	}
	for _, c := range []struct{ root, override string }{{"warning", "error"}, {"error", "warning"}} {
		got := lines(c.root, c.override)
		if len(got) != 1 || got[0].Verdict != wire.VerdictWeaker || slices.Equal(got[0].Folders, []string{"old"}) != (c.override == "warning") {
			t.Errorf("root %s, override %s: %+v", c.root, c.override, got)
		}
	}
	out := ask(`{"defaultSeverity":"warning","rules":{"color-no-hex":[true,{"severity":"error"}]},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":true}}]}`,
		`{"defaultSeverity":"warning","rules":{"color-no-hex":[true,{"severity":"error"}]}}`, hex)
	if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker || !slices.Equal(out.Lines[0].Folders, []string{"old"}) {
		t.Errorf("defaultSeverity: %+v", out.Lines)
	}
	scoped := hex
	scoped.Files = []string{"**/*.css"}
	out = ask(`{"rules":{},"overrides":[{"files":["**/*.css"],"rules":{"color-no-hex":true}}]}`, on, scoped)
	if len(out.Lines) != 0 || len(out.Unread) != 0 || len(out.Unseen) != 1 {
		t.Errorf("probe on: lines %+v, unread %+v, unseen %+v", out.Lines, out.Unread, out.Unseen)
	}
}

// TestCompareFollowsAClosedListOfKeys: a key or value that is not listed is said.
func TestCompareFollowsAClosedListOfKeys(t *testing.T) {
	for name, texts := range map[string][]string{
		".stylelintrc.json": {`{"processors":["p"]}`, `{"quiet":true}`, `{"customSyntax":"./mine.js"}`, `{"overrides":[{"files":["a/**"],"processor":"p"}]}`,
			`{"customSyntax":"postcss-html","rules":{"color-no-hex":true}}`, `{"customSyntax":"postcss-styled-syntax"}`,
			`{"overrides":[{"files":["**/*.css"],"customSyntax":"postcss-html"}]}`, `{"overrides":[{"files":["**/*.{vue,scss}"],"customSyntax":"postcss-html"}]}`,
			`{"overrides":[{"files":["*.vue","src/**"],"customSyntax":"postcss-styled-syntax"}]}`, `{"overrides":[{"files":"!**/*.css","customSyntax":"postcss-html"}]}`,
			`{"overrides":[{"files":"src/**/*.css|src/**/*.tsx","customSyntax":"postcss-styled-syntax"}]}`},
		"stylelint.config.js": {`module.exports = { ...base };`, `const rules = {}; module.exports = { rules };`, `module.exports = { rules: pick() };`,
			`module.exports = { customSyntax: require("postcss-scss") };`},
	} {
		for _, text := range texts {
			if keys, _ := notFollowed(name, text); len(keys) == 0 {
				t.Errorf("not said: %s", text)
			}
		}
	}
	for name, text := range map[string]string{
		".stylelintrc.yaml":   "rules:\n  color-no-hex: true\noverrides:\n  - files: old/**\n    customSyntax: postcss-scss\n",
		".stylelintrc.json":   `{"$schema":"x","defaultSeverity":"warning","plugins":["stylelint-order"],"ignoreDisables":true}`,
		".stylelintrc":        `{"customSyntax":"postcss-less","overrides":[{"files":["*.vue","**/*.{html,svelte}"],"customSyntax":"postcss-html"},{"files":"src/**/*.tsx","customSyntax":"postcss-styled-syntax"}]}`,
		"stylelint.config.js": "// mine\nmodule.exports = {\n  /* all */ extends: ['./.gragas/presets/stylelint/x.json'],\n  rules: { 'color-no-hex': true, },\n};\n",
	} {
		if keys, own := notFollowed(name, text); len(keys) != 0 || own {
			t.Errorf("%s: %v %v", text, keys, own)
		}
	}
	if _, own := notFollowed(".stylelintrc.json", `{"plugins":["./mine.js"]}`); !own {
		t.Error("a plugin of the project's own is not said")
	}
}

// TestCompareWhatAnOverrideAlonePutsHigher: an override above a warning of ours is stricter, and a rule only an
// override sets is named.
func TestCompareWhatAnOverrideAlonePutsHigher(t *testing.T) {
	ask := func(text string, entry wire.BuildEntry) wire.CompareResponse {
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry}}},
			Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(text)}}},
			Results:     []wire.Result{ran(0, `{"rules":{"color-no-hex":[true,{"severity":"warning"}]}}`, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	hex := preset("color-no-hex", "", "hex")
	hex.Severity = wire.SeverityWarning
	out := ask(`{"rules":{"color-no-hex":[true,{"severity":"warning"}]},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":[true,{"severity":"error"}]}}]}`, hex)
	if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictStricter || out.Lines[0].Looser == nil || *out.Lines[0].Looser {
		t.Errorf("lines %+v", out.Lines)
	}
	out = ask(`{"extends":"./x.json","rules":{},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":true}}]}`, hex)
	said := slices.ContainsFunc(out.Unseen, func(u wire.Unread) bool { return strings.Contains(u.Why, "only an override sets color-no-hex in") })
	if !said {
		t.Errorf("unseen %+v", out.Unseen)
	}
}

// TestCompareTakesThePlacedFileByItsWholePath: another project's placed file is not ours.
func TestCompareTakesThePlacedFileByItsWholePath(t *testing.T) {
	const placed = ".gragas/presets/stylelint/x.json"
	for name, text := range map[string]string{
		".stylelintrc.json":   `{"extends":["./vendor/` + placed + `"]}`,
		".stylelintrc":        `{"extends":"../other/` + placed + `"}`,
		".stylelintrc.yml":    "extends: pkg/" + placed + "\n",
		"stylelint.config.js": `module.exports = { extends: ["./vendor/` + placed + `"] };`,
	} {
		if !goesBeyond(name, text) {
			t.Errorf("not said: %s", text)
		}
	}
	for name, text := range map[string]string{
		".stylelintrc.json":       `{"extends":["./` + placed + `","` + placed + `"]}`,
		"web/.stylelintrc.json":   `{"extends":"../` + placed + `"}`,
		"web/stylelint.config.js": `module.exports = { extends: ["../` + placed + `"] };`,
	} {
		if goesBeyond(name, text) {
			t.Errorf("said: %s", text)
		}
	}
}

// TestCompareGivesTheirsOnARuleThatIsOff: a weaker line says the project's whole value, a rule that is off too, so that
// it can be recorded and a later, looser one told from it.
func TestCompareGivesTheirsOnARuleThatIsOff(t *testing.T) {
	scoped := preset("color-no-hex", "", "hex")
	scoped.Files = []string{"**/*.css"}
	for _, c := range []struct {
		name, own, print string
		entry            wire.BuildEntry
		theirs           string
	}{
		{"off where the probe is", `{"rules":{"color-no-hex":null}}`, `{"rules":{"color-no-hex":null}}`, scoped, `{"severity":"off"}`},
		{"off in an override", `{"rules":{"color-no-hex":true},"overrides":[{"files":["old/**"],"rules":{"color-no-hex":null}}]}`,
			`{"rules":{"color-no-hex":[true]}}`, preset("color-no-hex", "", "hex"), `{"files":["old/**"],"severity":"off"}`},
	} {
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{c.entry}}},
			Own:         []wire.File{{Path: ".stylelintrc.json", Data: wire.Bytes{Data: []byte(c.own)}}},
			Results:     []wire.Result{ran(0, c.print, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker || string(out.Lines[0].Theirs) != c.theirs {
			t.Errorf("%s: lines %+v, not seen %+v; want a weaker line with theirs %s", c.name, out.Lines, notSeen(out), c.theirs)
		}
	}
}

// TestCompareChangesTheirsWhenAnOverrideTakesMoreFiles: an override's line is recorded by its theirs and by its folders
// or its own first line, and none of those says which files it takes.
func TestCompareChangesTheirsWhenAnOverrideTakesMoreFiles(t *testing.T) {
	theirs := func(name, own string) string {
		t.Helper()
		out, err := Stylelint{}.Compare(wire.CompareRequest{
			ToolVersion: "18.2.0",
			Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{preset("color-no-hex", "", "hex")}}},
			Own:         []wire.File{{Path: name, Data: wire.Bytes{Data: []byte(own)}}},
			Results:     []wire.Result{ran(0, `{"rules":{"color-no-hex":[true]}}`, "", "")},
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker {
			t.Fatalf("%s: lines %+v, not seen %+v; want one weaker line", own, out.Lines, notSeen(out))
		}
		return string(out.Lines[0].Theirs)
	}
	json := func(glob string) string {
		return "{\n  \"rules\": {\"color-no-hex\": true},\n  \"overrides\": [\n    {\n      \"files\": [\"" + glob +
			"\"],\n      \"rules\": {\"color-no-hex\": null}\n    }\n  ]\n}\n"
	}
	script := func(glob string) string {
		return "// mine\nexport default {\n  \"rules\": {\"color-no-hex\": [true]},\n  \"overrides\": [{\"files\": [\"" + glob +
			"\"], \"rules\": {\"color-no-hex\": null}}]\n};\n"
	}
	for _, c := range []struct{ file, before, after string }{
		{".stylelintrc.json", json("old/**"), json("**")},
		{builtName, script("**/*.test.css"), script("**/*.css")},
	} {
		if was, is := theirs(c.file, c.before), theirs(c.file, c.after); was == is {
			t.Errorf("%s: theirs stays %s", c.file, was)
		}
	}
}
