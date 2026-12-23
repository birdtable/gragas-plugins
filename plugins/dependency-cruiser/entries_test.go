package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestAnEntrySaysWhatTheConfigLeavesOut: an option that can leave part of the graph out is in every entry's options,
// under config.options beside the rule's from; an option at its default, and one that leaves the graph whole, is not.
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
			`"tool_version":"18.9.0"},"contract":3,"features":[],"op":"entries"}`)))
	}
	if out := read(plain); strings.Contains(out, "config.options") {
		t.Errorf("the defaults carry options: %s", out)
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

// TestNoCacheAndNoHiddenOption: no run writes the tool's cache, whatever the config says; and builtInModules, which the
// report does not print, is refused by name, since a name added to it takes the finding on a missing module away.
func TestNoCacheAndNoHiddenOption(t *testing.T) {
	plan := func(config, on string) string {
		text, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer(t, []byte(`{"body":{"config":[{"data":{"text":`+string(text)+`},"path":".dependency-cruiser.json"}],`+
			`"fixtures":["a.js"],"for":"`+on+`","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"18.9.0"},"contract":3,"features":[],"op":"plan"}`)))
	}
	for _, on := range []string{"run", "config"} {
		if out := plan(`{"forbidden":[],"options":{"cache":true}}`, on); !strings.Contains(out, `"--no-cache"`) {
			t.Errorf("%s: the cache is not off: %s", on, out)
		}
		out := plan(`{"forbidden":[],"options":{"builtInModules":{"add":["x"]}}}`, on)
		if !strings.Contains(out, `"refused"`) || !strings.Contains(out, "builtInModules") {
			t.Errorf("%s: builtInModules is not refused by name: %s", on, out)
		}
	}
}
