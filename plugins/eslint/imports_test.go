package main

import (
	"slices"
	"strings"
	"testing"
)

// TestTheFilesAConfigImportsByRelativePaths: found in the code alone, each by the path it is read at from the config's
// folder. A package is no file of the project's, and the built file has its own read.
func TestTheFilesAConfigImportsByRelativePaths(t *testing.T) {
	for _, c := range []struct {
		from, text string
		want       []string
	}{
		{"", `import team from "./team.config.js";`, []string{"team.config.js"}},
		{"", `import "./a.js"; export * from './b.mjs'; export { x } from "./c.cjs";`, []string{"a.js", "b.mjs", "c.cjs"}},
		{"", "const a = require(\"./a.cjs\"), b = await import(`./b.js`);", []string{"a.cjs", "b.js"}},
		{"", `import a from "./conf/./x.js"; import b from "./conf/x.js";`, []string{"conf/x.js"}},
		{"conf/x.js", `import y from "../y.js"; import z from "./z.js";`, []string{"conf/z.js", "y.js"}},
		{"", "// import a from \"./no.js\";\n/* require(\"./no.js\") */\nconst s = 'import \"./no.js\"', r = /require\\(\".\\/no\"\\)/;", nil},
		{"", `import js from "@eslint/js"; import own from "team-config"; x.require(name);`, nil},
		{"", `import preset from "` + builtTarget + `";`, nil},
		{"", `const here = import.meta.dirname;`, nil},
	} {
		got, err := imported(c.from, c.text)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("imported(%q, %q) = %q, %v, want %q", c.from, c.text, got, err, c.want)
		}
	}
}

// TestWhatAConfigImportsAndIsNotRead: each is refused in its own words, and none is passed over.
func TestWhatAConfigImportsAndIsNotRead(t *testing.T) {
	for _, c := range []struct{ from, text, why string }{
		{"", `import a from "../a.js";`, "leads out of the config's folder"},
		{"", `import a from "./../a.js";`, "leads out of the config's folder"},
		{"conf/x.js", `import a from "../../a.js";`, "leads out of the config's folder"},
		{"", `import a from "/etc/a.js";`, "an absolute path"},
		{"", `import a from "file:///a.js";`, "an absolute path"},
		{"", `import a from "#team";`, "an import of package.json"},
		{"", `import a from "./a.js?raw";`, "a sign that is read"},
		{"", `import a from "./%61.js";`, "a sign that is read"},
		{"", `import a from "./*.js";`, "a sign that is read"},
		{"", `import a from "./{a,b}.js";`, "a sign that is read"},
		{"", `import a from "./\x61.js";`, "a sign that is read"},
		{"", `const a = require(name);`, "not one literal text"},
		{"", `const a = await import("./" + name);`, "not one literal text"},
		{"", "const a = require(`./${name}.js`);", "not one literal text"},
		{"", "const a = `${require(\"./a.js\")}`;", "not one literal text"},
		{"", `import a from "./node_modules/a.js";`, "installed packages"},
		{"", `import a from "./.gragas/other.js";`, "below .gragas"},
	} {
		got, err := imported(c.from, c.text)
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("imported(%q, %q) = %q, %v, want a refusal with %q", c.from, c.text, got, err, c.why)
		}
	}
}
