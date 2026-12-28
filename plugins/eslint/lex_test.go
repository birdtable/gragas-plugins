package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestACommentSignInATextHidesNothing: "/*" and "//" in a template text or a regular expression do not start a comment,
// so what follows them is still read.
func TestACommentSignInATextHidesNothing(t *testing.T) {
	config := func(objects string) []wire.Config {
		return []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n" + objects + "\n];\n")}}}
	}
	const later = `{ files: ["**/legacy/**"], rules: { "some-rule": "off" } }`
	for _, before := range []string{
		"{ rules: { \"no-restricted-imports\": [\"error\", { patterns: [`${scope}/*`] }] } },\n",
		"{ rules: { r: [\"error\", { p: [`${a ? `${b}}` : \"`\"}/*`] }] } },\n",
		"{ rules: { r: [\"error\", { p: `\\`${a}/*` }] } },\n",
		`{ rules: { r: ["error", { p: /^https:\/\// }] } }, `,
		"{ rules: { r: [\"error\", { p: /[/*]/ }] } },\n",
		"{ rules: { r: [\"error\", { p: (s) => { return /[/*]/.test(s) } }] } },\n",
		"{ rules: { r: [\"error\", { p: (s) => /[\"']\\/*/.test(s) }] } },\n",
	} {
		if got := patterns(config(before + later)); !slices.Contains(got, "**/legacy/**") {
			t.Errorf("%s: patterns %q", before, got)
		}
	}
	list := "files: [`${dir}/*.ts`]"
	if got := unseen(config("{ " + list + ", rules: {} },\n" + later)); !slices.Contains(got, list) {
		t.Errorf("a list that is built is not named: %q", got)
	}
	// a division is not a regular expression, and a comment after it is one
	if got := patterns(config("{ settings: { a: 1 / 2 /* files: [\"gone/**\"] */ } },\n" + later)); !slices.Equal(got, []string{"**/legacy/**"}) {
		t.Errorf("after a division: %q", got)
	}
}

// TestAnObjectIsReadWhereJavaScriptReadsIt: what follows each of these is code to JavaScript, so it is read.
func TestAnObjectIsReadWhereJavaScriptReadsIt(t *testing.T) {
	const later = `{ files: ["**/legacy/**"], rules: { "some-rule": "off" } }`
	in := func(before string) string { return "export default [\n" + before + later + "\n];\n" }
	for name, text := range map[string]string{
		"a comment ended by CR":                  in("// a note\r"),
		"a comment ended by U+2028":              in("// a note\u2028"),
		"a comment ended by U+2029":              in("// a note\u2029"),
		"a comment in a template":                in("{ a: `${ 1 // a note\u2028}` }, "),
		"a text holding U+2028":                  in("{ a: \"x\u2028/*\" },\n"),
		"a quote in an expression after U+2028":  in("{ a: // a note\u2028/[\"']/ }, "),
		"a quote in an expression after a blank": in("{ a: // a note\n\u00a0/[/*]/ },\n") + "/* b */\n",
		"a text carried over CR LF":              in("{ a: \"x\\\r\n/*\" },\n"),
		"a first line with a comment sign":       "#!/*\n" + in(""),
		"a first line with a backtick":           "#!`\n" + in("{ a: \"`/*\" },\n") + "/* b */\n",
		"a whole CR LF file":                     strings.ReplaceAll("// a note\n"+in("/* b */\n"), "\n", "\r\n"),
	} {
		config := []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(text)}}}
		if got := patterns(config); !slices.Equal(got, []string{"**/legacy/**"}) {
			t.Errorf("%s: patterns %q", name, got)
		}
	}
}

// TestACommentOfACommonJSFileIsNamed: "<!--" and "-->" open a comment in one kind of file alone, so the config is named.
func TestACommentOfACommonJSFileIsNamed(t *testing.T) {
	named := func(text string) []string {
		return unseen([]wire.Config{{Path: "eslint.config.cjs", Data: &wire.Bytes{Data: []byte(text)}}})
	}
	for text, want := range map[string]string{
		"<!-- `\nmodule.exports = [];\n":      "<!--",
		"module.exports = [];\n --> `\n":      "-->",
		"module.exports = [];\u2028--> `\n":   "-->",
		"module.exports = [];\n\u00a0--> `\n": "-->",
		"\ufeff--> `\nmodule.exports = [];\n": "-->",
		"module.exports = [];/*\n*/--> `\n":   "-->",
	} {
		if got := named(text); !slices.Contains(got, want) {
			t.Errorf("%q: %q does not name %q", text, got, want)
		}
	}
	if got := named("module.exports = [{ a: \"<!--\" }]; // -->\n"); len(got) != 0 {
		t.Errorf("in a text and a comment: %q", got)
	}
}

// TestAConfigIsBareOnlyAsJavaScriptReadsIt: an object added after a comment's end is added.
func TestAConfigIsBareOnlyAsJavaScriptReadsIt(t *testing.T) {
	bareConfig := "import built from \"" + builtTarget + "\";\nexport default built;\n"
	config := func(text string) []wire.Config {
		return []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(text)}}}
	}
	for _, end := range []string{"\n", "\r", "\r\n", "\u2028", "\u2029"} {
		if addsNothing(config(bareConfig + "// a note" + end + "built.push({ rules: {} });\n")) {
			t.Errorf("%q: a config that adds an object is called bare", end)
		}
		if !addsNothing(config("// a note" + end + bareConfig)) {
			t.Errorf("%q: a bare config under a comment is not called bare", end)
		}
	}
}

// TestAKeyIsFoundWhateverBlankStandsBeforeItsColon: JavaScript's blanks are more than "\s" takes.
func TestAKeyIsFoundWhateverBlankStandsBeforeItsColon(t *testing.T) {
	for _, gap := range []string{"\u00a0", "\v", "// a note\u2028", "/* b */\u00a0"} {
		config := []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n{ files" + gap + ": [\"**/legacy/**\"], rules" + gap + ": { \"some-rule\": \"off\" } }\n];\n")}}}
		if got := patterns(config); !slices.Equal(got, []string{"**/legacy/**"}) {
			t.Errorf("%q: patterns %q", gap, got)
		}
		// quietRules names the rules of an object whose files the read does not follow, so these are built.
		built := []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n{ files" + gap + ": list, rules" + gap + ": { \"some-rule\": \"off\" } }\n];\n")}}}
		if got := quietRules(built); len(got["some-rule"]) == 0 {
			t.Errorf("%q: the rule that is off is not found: %v", gap, got)
		}
	}
}

// TestAPatternCarriedOverALinesEndIsNamed: JavaScript reads one text there, and the read does not follow it.
func TestAPatternCarriedOverALinesEndIsNamed(t *testing.T) {
	for _, end := range []string{"\n", "\r\n"} {
		config := []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n{ files: [\"**/leg\\" + end + "acy/**\"], rules: {} }\n];\n")}}}
		if got := unseen(config); !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "files: ") }) {
			t.Errorf("%q: not named: %q", end, got)
		}
	}
}
