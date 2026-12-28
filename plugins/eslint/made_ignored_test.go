package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestAMadeFolderIgnoredAsAWholeIsNotProbed(t *testing.T) {
	const whole = `{ignores: ["**/dist/**", "**/coverage/**", "**/.cache/**", "**/.sst/**", "**/cdk.out/**", "**/*.gen.ts"]}`
	const built = "import rulebook from \"./.gragas/presets/eslint/eslint.config.mjs\";\n"
	for _, c := range []struct {
		name, config string
		probes       int
	}{
		{"the documented config", built + "const tests = [\"**/*.test.ts\"];\nexport default [\n" + whole + ",\n...rulebook,\n{files: tests, ...off},\n];", 6},
		{"a spread after", built + `export default [{ignores: ["dist/**"]}, ...other]`, 4},
		{"a spread before", `export default [...other, {ignores: ["dist/**"]}]`, 2},
		{"the rulebook changed", built + `rulebook.push(other); export default [{ignores: ["dist/**"]}, ...rulebook]`, 4},
		{"a name after", `export default [{ignores: ["dist/**"]}, other]`, 4},
		{"an object spread after", `export default [{ignores: ["dist/**"]}, {...other}]`, 4},
		{"a longer list after", `export default [{ignores: ["dist/**"]}].concat(other)`, 4},
		{"a name and other shapes", `export default defineConfig([{name: "made", ignores: ["dist", "coverage/", "./.cache/**"]}])`, 2},
		{"globalIgnores", `export default defineConfig([globalIgnores(["dist/**"])])`, 2},
		{"brought back", `export default [{ignores: ["dist/**"]}, {ignores: ["!dist/keep.js"]}]`, 4},
		{"another negation", `export default [{ignores: ["dist/**", "!keep/**"]}]`, 6},
		{"files before", `export default [{files: ["dist/**/*.js"]}, {ignores: ["dist/**"]}]`, 4},
		{"files after", `export default [{ignores: ["dist/**"]}, {files: ["dist/**"], rules: {}}]`, 4},
		{"files by a variable", "const made = [\"dist/**\"];\nexport default [{ignores: [\"dist/**\"]}, {files: made}]", 4},
		{"beside files", `export default [{files: ["**/*.js"], ignores: ["dist/**"]}]`, 4},
		{"beside rules", `export default [{ignores: ["dist/**"], rules: {}}]`, 4},
		{"a folder in it", `export default [{ignores: ["dist/gen"]}]`, 4},
		{"some files of it", `export default [{ignores: ["dist/*.js"]}]`, 4},
		{"a variable", "const made = [\"x\"];\nexport default [{ignores: [\"dist/**\"]}, {ignores: made}]", 4},
		{"a spread in the list", `export default [{ignores: ["dist/**", ...more]}]`, 4},
		{"a function", `export default [{ignores: ["dist/**"]}, {ignores: made()}]`, 4},
		{"a spread in the object", `export default [{...base, ignores: ["dist/**"]}]`, 4},
		{"an ignore file", `export default [includeIgnoreFile(path), {ignores: ["dist/**"]}]`, 4},
		{"an object kept aside", `const made = {ignores: ["dist/**"]}; export default [{...made, files: ["a.js"]}]`, 4},
		{"inside extends", `export default [{files: ["a.js"], extends: [{ignores: ["dist/**"]}]}]`, 4},
		{"extends beside files", `export default defineConfig([{ignores: ["dist/**"]}, {files: ["**/*.js"], extends: [other]}])`, 4},
		{"a spread beside files in a call", `export default defineConfig([{ignores: ["dist/**"]}, {files: ["a.js"], ...other}])`, 4},
		{"a list chosen", `export default process.env.CI ? base : [{ignores: ["dist/**"]}]`, 4},
		{"another list exported", `export default config; const made = [{ignores: ["dist/**"]}]`, 4},
		{"a computed key after", `export default [{ignores: ["dist/**"]}, {["ignores"]: made}]`, 4},
		{"an escaped negation", `export default [{ignores: ["dist/**"]}, {ignores: ["\x21dist/**"]}]`, 4},
	} {
		config := []wire.Config{{Path: "eslint.config.js", Data: &wire.Bytes{Data: []byte(c.config)}}}
		if got := probed(config); len(got) != c.probes {
			t.Errorf("%s: %d probes %q, want %d", c.name, len(got), got, c.probes)
		}
	}
	kept := []wire.Config{{Path: "eslint.config.js", Data: &wire.Bytes{Data: []byte("export default [" + whole + "]")}}}
	if got := probedFolders(kept); !slices.Equal(got, []string{".sst/", "cdk.out/"}) {
		t.Errorf("the folders probed are %q", got)
	}
}
