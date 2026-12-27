package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAKeyTheReadCannotFollowIsNamed: an object of a config that holds rules and a key that is computed or written with
// an escape is named, and a computed name of a rule, a global or a setting is not.
func TestAKeyTheReadCannotFollowIsNamed(t *testing.T) {
	read := func(object string) []string {
		return unseen([]wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte("export default [\n  " + object + ",\n];\n")}}})
	}
	for _, key := range []string{`["fi" + "les"]`, `["files"]`, `[scope]`, `fil\u0065s`, `"fi\x6ces"`} {
		for _, holds := range []string{`rules: { "no-var": "off" }`, `plugins: {}`, `languageOptions: {}`} {
			object := "{ " + key + `: ["src/**"], ` + holds + " }"
			if got := read(object); !slices.Contains(got, "key: "+key) {
				t.Errorf("%s: named %q", object, got)
			}
		}
	}
	for _, object := range []string{
		"{ rules: { [`${p}/x`]: \"off\", [name]: \"off\" } }",
		`{ files: ["src/**"], languageOptions: { globals: { [name]: "readonly" } }, settings: { [name]: 1 }, rules: {} }`,
		`{ files: ["src/**"], rules: { "no-restricted-syntax": ["error", { selector: "A[b='\n']", message: "x\ny" }] } }`,
		`{ name: ci ? "a\n" : "b", rules }`,
	} {
		if got := read(object); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "key: ") }) {
			t.Errorf("%s: named %q", object, got)
		}
	}
}
