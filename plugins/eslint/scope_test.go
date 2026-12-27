package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// scoped is a request's config set, one eslint.config.mjs with the text.
func scoped(t *testing.T, text string) string {
	t.Helper()
	b, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return `[{"data":{"text":` + string(b) + `},"path":"eslint.config.mjs"}]`
}

func scopePlan(t *testing.T, config string, round int) string {
	t.Helper()
	return string(answer(t, []byte(fmt.Sprintf(`{"body":{"config":%s,"for":"config","have":[],"round":%d,"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"plan"}`, scoped(t, config), round))))
}

// TestTheReadProbesTheFoldersTheConfigNames: a JavaScript and a TypeScript file in each folder that files and ignores
// name, after the two at the root.
func TestTheReadProbesTheFoldersTheConfigNames(t *testing.T) {
	out := scopePlan(t, `export default [{files: ["tests/**/*.ts", "**/__tests__/**", "**/*.d.ts"]},
  {ignores: ['./src/legacy/**', "dist", "eslint.config.mjs", "!keep/**"]}, globalIgnores([`+"`vendor/`"+`])]`, 0)
	for _, dir := range []string{"", "tests/", "__tests__/", "src/legacy/", "dist/", "vendor/", "keep/"} {
		for _, probe := range probes {
			if !strings.Contains(out, `"path":"`+dir+probe+`"`) {
				t.Errorf("no probe %s%s: %s", dir, probe, out)
			}
		}
	}
	if got := strings.Count(out, `"--print-config"`); got != 14 || !strings.Contains(out, `"final":true`) {
		t.Errorf("got %d prints, want 14 in one final round: %s", got, out)
	}
}

// TestTheReadTakesUpToThreeRounds: a plan holds 16 steps, so more folders take more rounds, and more than 23 are
// refused with their number.
func TestTheReadTakesUpToThreeRounds(t *testing.T) {
	config := func(n int) string {
		var dirs []string
		for i := range n {
			dirs = append(dirs, fmt.Sprintf(`"d%02d/**"`, i))
		}
		return `export default [{ignores: [` + strings.Join(dirs, ",") + `]}]`
	}
	for round, want := range []int{16, 16, 16} {
		out := scopePlan(t, config(23), round)
		if got := strings.Count(out, `"--print-config"`); got != want || strings.Contains(out, `"final":true`) != (round == 2) {
			t.Errorf("round %d: got %d prints, want %d: %s", round, got, want, out)
		}
	}
	if out := scopePlan(t, config(24), 0); !strings.Contains(out, `"refused"`) || !strings.Contains(out, "24 folders") {
		t.Errorf("24 folders are not refused with their number: %s", out)
	}
}

// exceptionOf is the JSON of the exception of one folder ignored as a whole.
func exceptionOf(dir string) string {
	var files []string
	for _, ending := range []string{"js", "mjs", "cjs", "ts", "mts", "cts", "jsx", "tsx"} {
		files = append(files, `"**/`+dir+`**/*.`+ending+`"`)
	}
	return `{"files":[` + strings.Join(files, ",") + `],"on":false}`
}

// TestTheExceptionsFilesAreThoseTheBuiltFileLints: a glob for each ending of flatFiles, no more and no fewer.
func TestTheExceptionsFilesAreThoseTheBuiltFileLints(t *testing.T) {
	var endings []string
	for _, glob := range excepted([]string{"docs/"})[0].Files {
		ending, ok := strings.CutPrefix(glob, "**/docs/**/*.")
		if !ok {
			t.Fatalf("got the glob %s", glob)
		}
		endings = append(endings, ending)
	}
	if got := "**/*.{" + strings.Join(endings, ",") + "}"; got != flatFiles {
		t.Errorf("the exception names %s, the built file lints %s", got, flatFiles)
	}
}

// TestTheReadTellsWhereARuleIsNotOn: a rule on at the root and not on for a file of a linted folder says the folder in
// its options, a folder ignored as a whole is an exception, and one of made files that is ignored says nothing.
func TestTheReadTellsWhereARuleIsNotOn(t *testing.T) {
	run := func(text string) string {
		b, err := json.Marshal(text)
		if err != nil {
			t.Fatal(err)
		}
		return `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
	}
	both := run(`{"rules":{"no-var":[2],"no-alert":[2]}}`)
	less := run(`{"rules":{"no-var":[0],"no-alert":[2]}}`)
	none := run("undefined")
	have := []string{both, both, none, none, none, none, less, both}
	config := `export default [{ignores: ["dist/**", "src/**"]}, {files: ["tests/**"]}]`
	out := string(answer(t, []byte(`{"body":{"config":`+scoped(t, config)+`,"have":[`+strings.Join(have, ",")+
		`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"entries"}`)))
	for _, want := range []string{
		`{"key":"no-alert","on":true,"severity":"error","except":[` + exceptionOf("src/") + `]}`,
		`{"key":"no-var","on":true,"severity":"error","options":{"scope.notFor":["tests/"]},"except":[` + exceptionOf("src/") + `]}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("want %s: %s", want, out)
		}
	}
	if strings.Contains(out, "dist/") {
		t.Errorf("an ignored folder of made files is told: %s", out)
	}
}

// TestThePresetRefusesAScope: the folders a read tells are the config's, and no option of the rule.
func TestThePresetRefusesAScope(t *testing.T) {
	for _, member := range []string{notFor, onlyFor, "scope.notJudgedFor"} {
		err := refuseNoPlace([]wire.PresetEntry{{Key: "no-var", Rules: []string{"r"}, Target: "source", Severity: wire.SeverityError, Options: wire.Value(`{"` + member + `":["tests/"]}`)}})
		if err == nil || !strings.Contains(err.Error(), member) {
			t.Errorf("got %v, want a refusal naming %s", err, member)
		}
	}
}

func readOf(t *testing.T, config string, prints ...string) string {
	t.Helper()
	var have []string
	for _, p := range prints {
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		have = append(have, `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":`+string(b)+`},"step":0}`)
	}
	return string(answer(t, []byte(`{"body":{"config":`+scoped(t, config)+`,"have":[`+strings.Join(have, ",")+
		`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":4,"features":[],"op":"entries"}`)))
}

// TestTheReadRefusesFewerPrintsThanItAskedFor: without every print, a folder's rules would pass for the root's.
func TestTheReadRefusesFewerPrintsThanItAskedFor(t *testing.T) {
	p := `{"rules":{"no-var":[2]}}`
	out := readOf(t, `export default [{ignores: ["src/**"]}]`, p, p, p)
	if !strings.Contains(out, `"code":"unreadable`) || !strings.Contains(out, "3 prints") || !strings.Contains(out, "4") {
		t.Errorf("want a refusal that names 3 prints of 4: %s", out)
	}
}

// TestTheReadTellsAWeakerSeverityInAFolder: a folder that takes a rule from error to warning is told, one that takes it
// from warning to error is not.
func TestTheReadTellsAWeakerSeverityInAFolder(t *testing.T) {
	root, in := `{"rules":{"no-var":[2],"no-alert":[1]}}`, `{"rules":{"no-var":[1],"no-alert":[2]}}`
	out := readOf(t, `export default [{files: ["src/**"]}]`, root, root, in, in)
	if !strings.Contains(out, `{"key":"no-var","on":true,"severity":"error","options":{"scope.notFor":["src/"]},"except":[]}`) ||
		!strings.Contains(out, `{"key":"no-alert","on":true,"severity":"warning","except":[]}`) {
		t.Errorf("got %s", out)
	}
}

// TestTheReadNamesAPatternItDoesNotFollow: a folder named behind a wildcard is not looked at, and the read says which.
func TestTheReadNamesAPatternItDoesNotFollow(t *testing.T) {
	p := `{"rules":{"no-var":[2]}}`
	config := `export default [{files: ["src/**/legacy/**", "**/*.ts", "lib/*.js"]}, {ignores: ["{a,b}/**", "packages/*/dist/**"]}]`
	n := len(probed([]wire.Config{{Data: &wire.Bytes{Data: []byte(config)}}}))
	out := readOf(t, config, slices.Repeat([]string{p}, n)...)
	want := `{"key":"` + notLookedAtKey + `","on":true,"severity":"error","options":{"patterns":["src/**/legacy/**","{a,b}/**"]},"except":[]}`
	if !strings.Contains(out, want) {
		t.Errorf("want %s: %s", want, out)
	}
}

// TestThePresetRefusesTheUnlookedEntry: the entry names patterns of one config, so no preset writes it and no book can
// hold it.
func TestThePresetRefusesTheUnlookedEntry(t *testing.T) {
	err := refuseNoPlace([]wire.PresetEntry{{Key: notLookedAtKey, Severity: wire.SeverityError}})
	if err == nil || !strings.Contains(err.Error(), notLookedAtKey) {
		t.Fatalf("got %v, want a refusal naming %s", err, notLookedAtKey)
	}
}

// TestTheReadNamesWhatItPutsNoProbeIn: what leaves a folder without a probe is named, so a read is not clean over it.
func TestTheReadNamesWhatItPutsNoProbeIn(t *testing.T) {
	p := `{"rules":{"no-var":[2]}}`
	for _, c := range []struct{ name, config, want string }{
		{"a folder that is any one", `[{files: ["packages/*/**"]}]`, `["packages/*/**"]`},
		{"any folder of the root", `[{files: ["*/**"]}]`, `["*/**"]`},
		{"files under any one folder", `[{files: ["packages/*/*.js"]}]`, `["packages/*/*.js"]`},
		{"folders alone", `[{ignores: ["packages/*/"]}]`, `["packages/*/"]`},
		{"a letter no probe takes", `[{files: ["src/größe/**"]}]`, `["src/größe/**"]`},
		{"a plus", `[{files: ["packages/c++/**"]}]`, `["packages/c++/**"]`},
		{"a dollar", `[{files: ["apps/$shop/**"]}]`, `["apps/$shop/**"]`},
		{"an escape", `[{files: ["src/a\u0062/**"]}]`, `["src/a\\u0062/**"]`},
		{"a base path", `[{basePath: "web", files: ["**/*.js"]}]`, `["basePath"]`},
		{"a name", `[{files: legacy}]`, `["files: legacy"]`},
		{"a spread", `[{ignores: [...tests]}]`, `["ignores: [...tests]"]`},
		{"a made folder behind a wildcard, under files", `[{files: ["packages/*/build/**"]}]`, `["packages/*/build/**"]`},
		{"the same, ignored", `[{ignores: ["packages/*/build/**"]}]`, ""},
		{"a built list of ignores", `[globalIgnores(skipped)]`, `["ignores: skipped"]`},
		{"a shorthand", `[{files, rules: {}}]`, `["files: files"]`},
		{"nothing", "[{files: [\n// the tests\n[\"test/**\", \"**/*.ts\"], /* more */ `lib/**`]}, {ignores: \"dist/**\"}]", ""},
	} {
		config := "export default " + c.config
		n := len(probed([]wire.Config{{Data: &wire.Bytes{Data: []byte(config)}}}))
		out := readOf(t, config, slices.Repeat([]string{p}, n)...)
		want := `{"key":"` + notLookedAtKey + `","on":true,"severity":"error","options":{"patterns":` + c.want + `},"except":[]}`
		if c.want == "" && strings.Contains(out, notLookedAtKey) {
			t.Errorf("%s: named: %s", c.name, out)
		} else if c.want != "" && !strings.Contains(out, want) {
			t.Errorf("%s: want %s: %s", c.name, want, out)
		}
	}
}

// TestTheReadKeepsAnOptionThatIsNoObject: a rule a folder has off keeps a text or a list for its option beside the folders.
func TestTheReadKeepsAnOptionThatIsNoObject(t *testing.T) {
	config := `export default [{files: ["src/**"]}]`
	for _, c := range []struct{ name, root, folder, want string }{
		{"a text", `{"rules":{"eqeqeq":[2,"always"]}}`, `{"rules":{"eqeqeq":[0]}}`, `"scope.notFor":["src/"],"scope.options":"always"`},
		{"an ignored folder", `{"rules":{"eqeqeq":[2,"always"]}}`, "undefined", `"options":"always","except":[` + exceptionOf("src/") + `]`},
		{"a list", `{"rules":{"eqeqeq":[2,["a","b"]]}}`, `{"rules":{"eqeqeq":[0]}}`, `"scope.notFor":["src/"],"scope.options":["a","b"]`},
	} {
		out := readOf(t, config, c.root, c.root, c.folder, c.folder)
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: want %s: %s", c.name, c.want, out)
		}
	}
	err := refuseNoPlace([]wire.PresetEntry{{Key: "eqeqeq", Severity: wire.SeverityError, Options: wire.Value(`{"scope.options":"always"}`)}})
	if err == nil || !strings.Contains(err.Error(), keptOptions) {
		t.Errorf("got %v, want a refusal naming %s", err, keptOptions)
	}
}

// TestTheReadNamesWhatAProjectWritesUnderThePresetsPatterns: the preset's own objects raise no entry, and a rule a
// project switches off or weakens under the same pattern is named.
func TestTheReadNamesWhatAProjectWritesUnderThePresetsPatterns(t *testing.T) {
	preset, err := buildFrom(t, []wire.PresetEntry{
		{Key: "no-var", Rules: []string{"r"}, Target: "source", Severity: wire.SeverityError},
		{Key: "storybook/await-interactions", Rules: []string{"r"}, Target: "source", Severity: wire.SeverityWarning},
		{Key: "storybook/no-uninstalled-addons", Rules: []string{"r"}, Target: "source", Severity: wire.SeverityError},
	})
	if err != nil {
		t.Fatal(err)
	}
	own := preset.Files[0].Text
	const jsx, story = `"**/*.{jsx,tsx}"`, `"**/*.story.@(ts|tsx|js|jsx|mjs|cjs)"`
	const stories = `"**/*.stories.@(ts|tsx|js|jsx|mjs|cjs)"`
	for _, c := range []struct{ name, added, want string }{
		{"the preset as it is", "", ""},
		{"a rule on under jsx", `{files: [` + jsx + `], rules: {"no-var": ["error"], eqeqeq: 2}}`, ""},
		{"a rule off under jsx", `{files: [` + jsx + `], rules: {"no-var": "off"}}`, jsx},
		{"a rule weaker under jsx", `{files: [` + jsx + `], rules: {"no-var": [1]}}`, jsx},
		{"jsx ignored", `{ignores: [` + jsx + `]}`, jsx},
		{"rules by name under jsx", `{files: [` + jsx + `], rules: relaxed}`, jsx},
		{"rules by shorthand under jsx", `{files: [` + jsx + `], rules}`, jsx},
		{"rules spread under jsx", `{files: [` + jsx + `], rules: {...relaxed}}`, jsx},
		{"an object spread under jsx", `{files: [` + jsx + `], ...relaxed}`, jsx},
		{"a rule off under story", `{files: [` + story + `], rules: {"no-var": "off"}}`, story},
		{"a storybook rule off under story alone", `{files: [` + story + `], rules: {"storybook/await-interactions": "off"}}`, story},
		{"a rule off under stories", `{files: [` + stories + `], rules: {"no-var": "off"}}`, stories},
		{"a storybook rule off under stories in a folder", `{files: ["src/**/*.stories.ts"], rules: {"storybook/await-interactions": "off"}}`, `"src/**/*.stories.ts"`},
		{"a storybook rule off under a stories pattern no probe takes", `{files: ["**/*.stories.@(tsx|jsx)"], rules: {"storybook/await-interactions": "off"}}`, `"**/*.stories.@(tsx|jsx)"`},
		{"a storybook rule off under a nested list", `{files: [["legacy/**", ` + stories + `]], rules: {"storybook/await-interactions": "off"}}`, stories},
		{"a storybook rule off under a main file no probe takes", `{files: [".storybook/main.@(cjs|ts)"], rules: {"storybook/no-uninstalled-addons": "off"}}`, `".storybook/main.@(cjs|ts)"`},
		{"a list changed after it is written", `{files: ["src/**"].concat(more), rules: {}}`, `"files: [\"src/**\"].concat(more)"`},
		{"a comment before a shorthand", `{ /* old */ files, rules: {} }`, `"files: files"`},
		{"extends under jsx", `{files: [` + jsx + `], extends: [relaxed]}`, jsx},
		{"a quoted extends under jsx", `{files: [` + jsx + `], "extends": [relaxed]}`, jsx},
	} {
		config := strings.Replace(own, "\n];\n", ",\n  "+c.added+"\n];\n", 1)
		if c.added == "" {
			config = own
		}
		n := len(probed([]wire.Config{{Data: &wire.Bytes{Data: []byte(config)}}}))
		out := readOf(t, config, slices.Repeat([]string{`{"rules":{"no-var":[2]}}`}, n)...)
		var want string
		if c.want != "" {
			want = `{"key":"` + notLookedAtKey + `","on":true,"severity":"error","options":{"patterns":[` + c.want + `]},"except":[]}`
		}
		if want == "" && strings.Contains(out, notLookedAtKey) || !strings.Contains(out, want) {
			t.Errorf("%s: want %q: %s", c.name, want, out)
		}
	}
}

// TestTheReadTellsAFolderThatHasARuleForOneKindOfFile: off at the root and on for TypeScript alone in a folder does
// not read as on for both there.
func TestTheReadTellsAFolderThatHasARuleForOneKindOfFile(t *testing.T) {
	off, on := `{"rules":{"no-var":[0]}}`, `{"rules":{"no-var":[2]}}`
	config := `export default [{files: ["src/**"]}]`
	both := `{"key":"no-var","on":true,"severity":"error","options":{"scope.onlyFor":["src/"]},"except":[]}`
	if out := readOf(t, config, off, off, on, on); !strings.Contains(out, both) {
		t.Errorf("on for both: want %s, got %s", both, out)
	}
	one := `{"key":"no-var","on":true,"severity":"error","options":{"scope.notFor":["src/"],"scope.onlyFor":["src/"]},"except":[]}`
	for _, out := range []string{readOf(t, config, off, off, off, on), readOf(t, config, off, off, on, off)} {
		if !strings.Contains(out, one) {
			t.Errorf("on for one: want %s, got %s", one, out)
		}
	}
}

// TestAnIgnoredFolderIsAnException: a folder the config ignores as a whole, at the root or deeper, is an exception on
// each rule that is on and is named by no options; with one kind of file still linted there it is told as before.
func TestAnIgnoredFolderIsAnException(t *testing.T) {
	root := `{"rules":{"no-var":[2],"no-alert":[0]}}`
	whole := readOf(t, `export default [{ignores: [".sst/**", "packages/a/gen/**"]}]`,
		root, root, "undefined", "undefined", "undefined", "undefined")
	for _, want := range []string{
		`{"key":"no-var","on":true,"severity":"error","except":[` + exceptionOf(".sst/") + `,` + exceptionOf("packages/a/gen/") + `]}`,
		`{"key":"no-alert","on":false,"except":[]}`,
	} {
		if !strings.Contains(whole, want) {
			t.Errorf("want %s: %s", want, whole)
		}
	}
	config := `export default [{ignores: ["gen/**"]}]`
	told := `{"key":"no-var","on":true,"severity":"error","options":{"scope.notFor":["gen/"]},"except":[]}`
	for _, out := range []string{readOf(t, config, root, root, "undefined", root), readOf(t, config, root, root, root, "undefined")} {
		if !strings.Contains(out, told) {
			t.Errorf("one kind ignored: want %s: %s", told, out)
		}
	}
}

// TestAConfigThatIgnoresNothingSaysSo: every entry of a read says its exceptions, the one the read adds itself too.
func TestAConfigThatIgnoresNothingSaysSo(t *testing.T) {
	p := `{"linterOptions":{"noInlineConfig":true},"rules":{"no-var":[2],"no-alert":[0]}}`
	out := readOf(t, `export default []`, p, p)
	if n := strings.Count(out, `"key":`); n != 3 || strings.Count(out, `"except":[]`) != n {
		t.Errorf("got %d entries, want 3, each with no exception: %s", n, out)
	}
}

// TestMoreExceptionsThanTheContractTakesAreOnePartial: the list is never cut.
func TestMoreExceptionsThanTheContractTakesAreOnePartial(t *testing.T) {
	dirs := slices.Repeat([]string{"gen/"}, mostExcepts)
	if got := excepted(dirs); len(got) != mostExcepts {
		t.Errorf("got %d exceptions, want %d", len(got), mostExcepts)
	}
	got := excepted(append(dirs, "out/"))
	if len(got) != 1 || !got[0].Partial || got[0].At != "ignores" || got[0].Files != nil || got[0].On != nil {
		t.Errorf("want one partial, got %+v", got)
	}
}
