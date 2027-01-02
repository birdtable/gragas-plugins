package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAnEntrySaysWhatTheConfigLeavesOut: an option that can leave part of the graph out is in every entry's options,
// under config.options beside the rule's from; an option at its default or at the value the built file sets, and one that leaves the graph whole, is not.
func TestAnEntrySaysWhatTheConfigLeavesOut(t *testing.T) {
	const plain = `"baseDir":"/s","outputTo":"-","outputType":"json","rulesFile":"/s/c","args":"probe.js","metrics":true,` +
		`"combinedDependencies":false,"exoticRequireStrings":[],"externalModuleResolutionStrategy":"node_modules",` +
		`"preserveSymlinks":false,"tsPreCompilationDeps":false,"moduleSystems":["cjs","es6","tsd","amd"]`
	read := func(options string) string {
		report, err := json.Marshal(`{"modules":[],"summary":{"violations":[],"optionsUsed":{` + options + `},` +
			`"ruleSetUsed":{"forbidden":[{"name":"a","severity":"error","from":{"path":"."},"to":{"circular":true}},` +
			`{"name":"b","severity":"warn","to":{"circular":true}}]}}}`)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer(t, []byte(`{"body":{"config":[],"have":[{"cut":false,"exit":0,"files":[],"kind":"run","round":0,`+
			`"stderr":{"text":""},"stdout":{"text":`+string(report)+`},"step":0}],"scratch":"/s","target":"source",`+
			`"tool_version":"18.9.0"},"contract":4,"features":[],"op":"entries"}`)))
	}
	if out := read(plain); strings.Contains(out, "config.options") {
		t.Errorf("the defaults carry options: %s", out)
	}
	if out := read(strings.Replace(plain, `"tsPreCompilationDeps":false`, `"tsPreCompilationDeps":true`, 1)); strings.Contains(out, "config.options") {
		t.Errorf("the value the built file sets is said: %s", out)
	}
	if out := read(plain + `,"cache":false`); strings.Contains(out, "config.options") {
		t.Errorf("a cache switched off carries options: %s", out)
	}
	if out := read(strings.Replace(plain, `"baseDir":"/s"`, `"baseDir":"/s/sub"`, 1)); !strings.Contains(out, `"config.options":{"baseDir":"/s/sub"}`) {
		t.Errorf("a moved baseDir is not said: %s", out)
	}
	out := read(strings.Replace(plain, `"cjs","es6","tsd","amd"`, `"amd"`, 1) + `,"exclude":{"path":"b"},"new":1`)
	const said = `"config.options":{"exclude":{"path":"b"},"moduleSystems":["amd"],"new":1}`
	if strings.Count(out, said) != 2 || !strings.Contains(out, `"path":"."`) {
		t.Errorf("want %s in both entries: %s", said, out)
	}
}

// TestAReadWithNoScratchFolderTakesTheConfigsFolder: a read-back may name no scratch folder. The baseDir the tool
// prints is then its own where it is the folder of the config it was given, and said where it is another.
func TestAReadWithNoScratchFolderTakesTheConfigsFolder(t *testing.T) {
	read := func(base string) string {
		report, err := json.Marshal(`{"modules":[],"summary":{"violations":[],"optionsUsed":{"baseDir":"` + base + `",` +
			`"rulesFile":"/s/c"},"ruleSetUsed":{"forbidden":[{"name":"a","severity":"error","from":{"path":"."},` +
			`"to":{"circular":true}}]}}}`)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer(t, []byte(`{"body":{"config":[],"have":[{"cut":false,"exit":0,"files":[],"kind":"run","round":0,`+
			`"stderr":{"text":""},"stdout":{"text":`+string(report)+`},"step":0}],"target":"source",`+
			`"tool_version":"18.9.0"},"contract":4,"features":[],"op":"entries"}`)))
	}
	if out := read("/s"); strings.Contains(out, "config.options") || !strings.Contains(out, `"path":"."`) {
		t.Errorf("the tool's own baseDir is said: %s", out)
	}
	if out := read("/s/sub"); !strings.Contains(out, `"config.options":{"baseDir":"/s/sub"}`) {
		t.Errorf("a moved baseDir is not said: %s", out)
	}
}

// TestNoCacheAndNoHiddenOption: every cruise has --no-cache, and builtInModules is refused by name.
func TestNoCacheAndNoHiddenOption(t *testing.T) {
	plan := func(config, on string) string {
		text, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer(t, []byte(`{"body":{"config":[{"data":{"text":`+string(text)+`},"path":".dependency-cruiser.json"}],`+
			`"fixtures":["a.js"],"for":"`+on+`","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"18.9.0"},"contract":4,"features":[],"op":"plan"}`)))
	}
	for _, on := range []string{"run", "config"} {
		if out := plan(`{"forbidden":[],"options":{"cache":true}}`, on); !strings.Contains(out, `"--no-cache"`) {
			t.Errorf("%s: the cache is not off: %s", on, out)
		}
		out := plan(`{"forbidden":[],"options":{"builtInModules":{"add":["x"]}}}`, on)
		if !strings.Contains(out, `"refused"`) || !strings.Contains(out, "builtInModules") {
			t.Errorf("%s: builtInModules is not refused by name: %s", on, out)
		}
		out = plan(`{"forbidden":[],"options":{"extraExtensionsToScan":[".js"]}}`, on)
		if !strings.Contains(out, `"refused"`) || !strings.Contains(out, "extraExtensionsToScan") {
			t.Errorf("%s: extraExtensionsToScan is not refused by name: %s", on, out)
		}
	}
}

// TestUnsupportedKeyAlone: an unsupported key counts where it can be a key, not in a comment, a rule's name or another
// plain text. Where the text cannot be told apart it is refused.
func TestUnsupportedKeyAlone(t *testing.T) {
	refused := func(path, config string) error {
		return refuseUnsupportedOption([]wire.Config{{Path: path, Data: &wire.Bytes{Data: []byte(config)}}})
	}
	for _, key := range []string{"babelConfig", "builtInModules", "extraExtensionsToScan"} {
		for name, config := range map[string]string{
			"a rule's comment":   `{"forbidden":[{"name":"x","comment":"we do not use KEY"}]}`,
			"a rule's name":      `{"forbidden":[{"name":"no-KEY"}]}`,
			"a trailing comment": "module.exports = {forbidden: [], // no KEY here\n  options: {}};\n",
			"a block comment":    "/** KEY is left out, it's not supported */\nmodule.exports = {forbidden: []};\n",
		} {
			if err := refused(".dependency-cruiser.js", strings.ReplaceAll(config, "KEY", key)); err != nil {
				t.Errorf("%s, %s: refused: %v", key, name, err)
			}
		}
		for name, config := range map[string]string{
			"a bare key":             "module.exports = {options: {KEY: {}}};\n",
			"a quoted key":           `{"options":{"KEY":{}}}`,
			"a computed key":         "module.exports = {options: {[`KEY`]: {}}};\n",
			"beside a comment":       "// no KEY\nmodule.exports = {options: {KEY: {}}};\n",
			"after a comment's mark": "module.exports = {a: \"/*\", options: {KEY: {}}, b: \"*/\"};\n",
			"a member set later":     "const o = {};\no.KEY = {};\nmodule.exports = {options: o};\n",
			"in a text of JSON":      "module.exports = JSON.parse('{\"options\":{\"KEY\":{}}}');\n",
			"in a dotted path":       "const set = require('set');\nmodule.exports = set({}, \"options.KEY\", []);\n",
			"in a bracketed path":    "const set = require('set');\nmodule.exports = set({}, \"options['KEY']\", []);\n",
			"in a slashed path":      "const set = require('set');\nmodule.exports = set({}, '/options/KEY', []);\n",
			"in a text of YAML":      "const yaml = require('yaml');\nmodule.exports = yaml.parse(`options:\n  KEY: []\n`);\n",
			"in a text of TOML":      "const toml = require('toml');\nmodule.exports = toml.parse(`[options]\nKEY = []\n`);\n",
			"after a pattern":        "module.exports = {a: /'/, options: {KEY: {}}};\n",
			"in a built text":        "module.exports = {a: `${1} KEY`};\n",
			"after an HTML comment":  "module.exports = {options: {\n<!-- /*\n  KEY: {},\n<!-- */\n}};\n",
		} {
			if err := refused(".dependency-cruiser.js", strings.ReplaceAll(config, "KEY", key)); err == nil {
				t.Errorf("%s, %s: not refused", key, name)
			}
		}
	}
}

// TestBabelConfigIsRefused: the plan refuses the key by name. Set to null, left out or in a comment line it runs.
func TestBabelConfigIsRefused(t *testing.T) {
	plan := func(path, config string) string {
		text, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer(t, []byte(`{"body":{"config":[{"data":{"text":`+string(text)+`},"path":"`+path+`"}],`+
			`"fixtures":["a.js"],"for":"run","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"18.9.0"},"contract":4,"features":[],"op":"plan"}`)))
	}
	for path, config := range map[string]string{
		".dependency-cruiser.json":  `{"forbidden":[],"options":{"babelConfig":{"fileName":".babelrc"}}}`,
		".dependency-cruiser.js":    "module.exports = {forbidden: [], options: {babelConfig: {fileName: '.babelrc'}}};",
		"a.dependency-cruiser.js":   "module.exports = {forbidden: [], options: {\n/* a note\n// */ babelConfig: {fileName: '.babelrc'},\n}};",
		"c.dependency-cruiser.json": "{\"forbidden\":[],\"options\":{\"prefix\":\"a\\\n// \", \"babelConfig\":{}}}",
		"b.dependency-cruiser.js":   "// a note\r// another\rmodule.exports = {forbidden: [], options: {babelConfig: {fileName: '.babelrc'}}};",
	} {
		if out := plan(path, config); !strings.Contains(out, `"refused"`) || !strings.Contains(out, "babelConfig") {
			t.Errorf("babelConfig is not refused by name: %s", out)
		}
	}
	for path, config := range map[string]string{
		".dependency-cruiser.json":   `{"forbidden":[],"options":{"babelConfig":null}}`,
		".dependency-cruiser.js":     "module.exports = {forbidden: [], options: {\n  // babelConfig: {\n  //   fileName: '.babelrc'\n  // },\n  // builtInModules: {add: []},\n}};",
		".dependency-cruiser.cjs":    "module.exports = {forbidden: [], options: {}};",
		"crlf.dependency-cruiser.js": "module.exports = {forbidden: [], options: {\r\n  // babelConfig: {},\r\n}};",
	} {
		if out := plan(path, config); strings.Contains(out, `"refused"`) {
			t.Errorf("%s: a config that sets no babelConfig is refused: %s", path, out)
		}
	}
}
