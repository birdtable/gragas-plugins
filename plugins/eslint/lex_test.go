package main

import (
	"slices"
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
