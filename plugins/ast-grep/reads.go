package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ast-grep passes over a named file of a language no rule has, with no word, so the run would read as clean. The tables
// are those of the pinned 0.51.0, crates/language/src/lib.rs: the names a rule's language may be written as, whatever
// their case, and the extensions of each, case held.
var languages = []struct{ names, extensions string }{
	{"bash", "bash bats cgi command env fcgi ksh sh tmux tool zsh"},
	{"c", "c h"},
	{"cc c++ cpp cxx", "cc hpp cpp c++ hh cxx cu ino"},
	{"cs csharp", "cs"},
	{"css", "css scss"},
	{"dart", "dart"},
	{"ex elixir", "ex exs"},
	{"go golang", "go"},
	{"hs haskell", "hs"},
	{"hcl", "hcl nomad tf tfvars workflow"},
	{"html", "html htm xhtml"},
	{"java", "java"},
	{"javascript js jsx", "cjs js mjs jsx"},
	{"json", "json"},
	{"kotlin kt", "kt ktm kts"},
	{"lua", "lua"},
	{"markdown md", "markdown md"},
	{"nix", "nix"},
	{"php", "php"},
	{"py python", "py py3 pyi bzl bazel"},
	{"rb ruby", "rb rbw gemspec"},
	{"rs rust", "rs"},
	{"scala", "scala sc sbt"},
	{"sol solidity", "sol"},
	{"swift", "swift"},
	{"ts typescript", "ts cts mts"},
	{"tsx", "tsx"},
	{"yaml yml", "yaml yml"},
	{"zig", "zig"},
}

// inHTML is what ast-grep also reads an HTML file for: its style and script elements (crates/language/src/html.rs).
var inHTML = []string{"css", "javascript", "typescript", "tsx"}

// readExtensions is every extension a rule reads, of rules as readDocuments gives them. A rule whose language is not a
// string reads none, and so does every rule beside it.
func readExtensions(rules []byte) map[string]bool {
	read := map[string]bool{}
	var doc struct {
		Rules []struct {
			Language string `json:"language"`
		} `json:"rules"`
	}
	if json.Unmarshal(rules, &doc) != nil {
		return read
	}
	for _, r := range doc.Rules {
		for _, l := range languages {
			names := strings.Fields(l.names)
			if !slices.Contains(names, strings.ToLower(r.Language)) {
				continue
			}
			for _, e := range strings.Fields(l.extensions) {
				read[e] = true
			}
			if slices.ContainsFunc(names, func(n string) bool { return slices.Contains(inHTML, n) }) {
				read["html"], read["htm"], read["xhtml"] = true, true, true
			}
		}
	}
	return read
}

// extension is a file name's extension as ast-grep takes it: none for a name whose one dot opens it.
func extension(f string) string {
	base := path.Base(f)
	if i := strings.LastIndexByte(base, '.'); i > 0 {
		return base[i+1:]
	}
	return ""
}

// exitAgrees answers did not run for an exit of 1 with no match of severity error read: ast-grep exits 1 when such a rule
// matched, so what was read is not the report of that run.
func exitAgrees(have []wire.Result, resp wire.FindingsResponse) wire.FindingsResponse {
	exitedOne := slices.ContainsFunc(have, func(r wire.Result) bool { return r.Kind == wire.KindRun && r.Exit != nil && *r.Exit == 1 })
	isError := func(f wire.Finding) bool { return f.Severity == "error" }
	if !resp.Ran || !exitedOne || slices.ContainsFunc(resp.Findings, isError) {
		return resp
	}
	return wire.FindingsResponse{Why: "the tool exited 1, which says a rule of severity error matched, and no such match was read", Findings: []wire.Finding{}}
}
