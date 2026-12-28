package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func packages(values map[string]string) []wire.BuildPackage {
	rule := map[string]string{passKey: "tests.selection.8", providerKey: "tests.measures.5", globalsKey: "tests.runners.13"}
	entries := []wire.BuildEntry{}
	for _, k := range []string{passKey, providerKey, globalsKey} {
		v, ok := values[k]
		if !ok {
			continue
		}
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: k, Target: "config", Severity: wire.SeverityError, Rules: []string{rule[k]}}, Files: []string{}, Exempt: []string{}}
		if v != "" {
			e.Value = wire.Value(v)
		}
		entries = append(entries, e)
	}
	return []wire.BuildPackage{{Tags: []string{}, Entries: entries}}
}

var all = map[string]string{passKey: "false", providerKey: `"v8"`, globalsKey: "false"}

func own(files ...string) []wire.File {
	out := []wire.File{}
	for i := 0; i < len(files); i += 2 {
		out = append(out, wire.File{Path: files[i], Data: wire.Bytes{Data: []byte(files[i+1])}})
	}
	return out
}

func compare(t *testing.T, version string, files []wire.File) (lines string, unread []string) {
	t.Helper()
	got, err := Vitest{}.Compare(wire.CompareRequest{ToolVersion: version, Packages: packages(all), Own: files})
	if err != nil {
		t.Fatal(err)
	}
	found := []string{}
	for _, l := range got.Lines {
		found = append(found, fmt.Sprintf("%d %s", l.Line, l.Rule))
	}
	for _, u := range got.Unread {
		unread = append(unread, u.File+": "+u.Why)
	}
	return strings.Join(found, "; "), unread
}

// wrap is a config whose test object holds body, which starts on line 4.
func wrap(body string) string {
	return "import { defineConfig } from 'vitest/config'\nexport default defineConfig({\n  test: {\n    " + body + "\n  },\n})\n"
}

// TestCompare: each row's lines are "<line> <rule>".
func TestCompare(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"as asked":             {wrap("passWithNoTests: false, globals: false, coverage: { provider: 'v8' },"), ""},
		"nothing named":        {"export default {}\n", ""},
		"passes with none":     {wrap("passWithNoTests: true,"), "4 tests.selection.8"},
		"another provider":     {wrap("coverage: { provider: \"istanbul\" },"), "4 tests.measures.5"},
		"globals":              {wrap("'globals': true,"), "4 tests.runners.13"},
		"a comment":            {wrap("// passWithNoTests: true\n    /* globals: true */ name: 'passWithNoTests: true',"), ""},
		"a regex and a plugin": {"import a from 'a'\nimport { defineConfig } from 'vite'\nexport default defineConfig({ plugins: [a({ x: /}'/ })], test: { globals: true } });\n", "3 tests.runners.13"},
		"a template":           {wrap("name: `}${ {a: '`'}.a }`, globals: true,"), "4 tests.runners.13"},
	} {
		t.Run(name, func(t *testing.T) {
			lines, unread := compare(t, "5.0.5", own("vitest.config.ts", c.text))
			if lines != c.want || len(unread) != 0 {
				t.Errorf("got %q %q, want %q", lines, unread, c.want)
			}
		})
	}
}

// TestUnread: what is not the narrow form is never a pass.
func TestUnread(t *testing.T) {
	for name, text := range map[string]string{
		"a spread beside":        wrap("passWithNoTests: false, ...base,"),
		"a spread at the top":    "export default { test: {}, ...base }\n",
		"a computed key":         wrap("[key]: true,"),
		"a call":                 wrap("passWithNoTests: yes(),"),
		"a condition":            wrap("passWithNoTests: ci ? false : true,"),
		"a name":                 wrap("globals,"),
		"mergeConfig":            "import { mergeConfig } from 'vite'\nexport default mergeConfig(a, {})\n",
		"a function":             "import { defineConfig } from 'vite'\nexport default defineConfig(() => ({}))\n",
		"test by name":           "export default { test: shared }\n",
		"a slash after !":        wrap("a: x! / 1, globals: true, b: 2 / 1,"),
		"__proto__ at the top":   "export default { __proto__: { test: { globals: true } } }\n",
		"__proto__ in test":      wrap("'__proto__': { globals: true },"),
		"a key twice":            wrap("globals: false, globals: true,"),
		"test twice":             "export default { test: {}, test: { globals: true } }\n",
		"projects":               wrap("projects: ['a'],"),
		"another statement":      "const x = 1\nexport default {}\n",
		"a changed export":       "export default {} as const\n",
		"two objects":            "import { defineConfig } from 'vite'\nexport default defineConfig({}, {})\n",
		"another defineConfig":   "import { defineConfig } from './mine'\nexport default defineConfig({})\n",
		"a renamed import":       "import { x as defineConfig } from 'vite'\nexport default defineConfig({})\n",
		"commonjs":               "module.exports = {}\n",
		"an escaped key":         "export default { te\\u0073t: {} }\n",
		"a method":               wrap("globals() { return true },"),
		"a comment left open":    "export default {} /*",
		"a file past the size":   "export default {}\n//" + strings.Repeat("a", maxSize),
		"nesting past the limit": "export default { a: " + strings.Repeat("[", maxDepth+1) + strings.Repeat("]", maxDepth+1) + " }\n",
	} {
		t.Run(name, func(t *testing.T) {
			lines, unread := compare(t, "5.0.5", own("vitest.config.ts", text))
			if lines != "" || len(unread) != 1 {
				t.Errorf("got %q %q, want the file unread", lines, unread)
			}
		})
	}
}

// TestTheDefaultsHoldOverTheRange: gragas hands compare the lowest version the manifest serves.
func TestTheDefaultsHoldOverTheRange(t *testing.T) {
	for _, version := range []string{"3.0.0", "4.1.0", "5.0.5"} {
		if lines, unread := compare(t, version, own("vitest.config.ts", "export default {}\n")); lines != "" || len(unread) != 0 {
			t.Errorf("%s: got %q %q", version, lines, unread)
		}
	}
}

func TestWhichFileCounts(t *testing.T) {
	const weak = "export default { test: { globals: true } }\n"
	const fine = "export default {}\n"
	for name, c := range map[string]struct {
		files  []string
		lines  string
		unread int
	}{
		"vitest before vite": {[]string{"vite.config.ts", weak, "vitest.config.ts", fine}, "", 0},
		"vite alone":         {[]string{"vite.config.ts", weak}, "1 tests.runners.13", 0},
		"each folder":        {[]string{"a/vitest.config.ts", fine, "vitest.config.ts", weak}, "1 tests.runners.13", 0},
		"two of one name":    {[]string{"vitest.config.js", fine, "vitest.config.ts", weak}, "", 2},
		"a workspace file":   {[]string{"vitest.workspace.ts", fine}, "", 1},
		"a projects file":    {[]string{"vitest.projects.json", "[]"}, "", 1},
	} {
		t.Run(name, func(t *testing.T) {
			lines, unread := compare(t, "5.0.5", own(c.files...))
			if lines != c.lines || len(unread) != c.unread {
				t.Errorf("got %q %q", lines, unread)
			}
		})
	}
}

func TestNoConfigIsMissing(t *testing.T) {
	got, err := Vitest{}.Compare(wire.CompareRequest{Packages: packages(all), Own: []wire.File{}})
	if err != nil {
		t.Fatal(err)
	}
	rules := []string{}
	for _, m := range got.Missing {
		rules = append(rules, m.Rule)
	}
	if want := []string{"tests.measures.5", "tests.runners.13", "tests.selection.8"}; !slices.Equal(rules, want) {
		t.Errorf("missing %q, want %q", rules, want)
	}
}

func TestAnEntryWithNoValueIsNotDone(t *testing.T) {
	got, err := Vitest{}.Build(wire.BuildRequest{Packages: packages(map[string]string{globalsKey: ""})})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].What != "value" || got.Files[0].Text != header+"{}\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAValueOfAnotherKindIsRefused(t *testing.T) {
	for key, v := range map[string]string{passKey: `"no"`, providerKey: "true"} {
		if _, err := (Vitest{}).Build(wire.BuildRequest{Packages: packages(map[string]string{key: v})}); err == nil {
			t.Errorf("%s took %s", key, v)
		}
	}
}
