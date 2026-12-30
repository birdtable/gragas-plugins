package main

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// follow.go is the keys of a config that compare follows, each with what its value may be: a closed list. Any other key
// or value may change what some file is checked with, so compare says it and calls nothing beside it covered.

// notFollowed is each key that is not followed, and whether a plugin of the project's own may register any prefix.
func notFollowed(name, text string) (keys []string, ownPlugin bool) {
	doc := writtenOut(name, text)
	if doc == nil {
		return []string{"more than one object written out"}, false
	}
	var walk func(object *yaml.Node, inside bool)
	walk = func(object *yaml.Node, inside bool) {
		for key, value := range pairs(object) {
			switch {
			case key == "rules" && value.Kind == yaml.MappingNode:
			case key == "name" || key == "files" && inside:
			case key == "customSyntax" && every(value, func(s string) bool {
				// postcss-html and postcss-styled-syntax read a style sheet as something else and find nothing in it.
				return slices.Contains(sheetSyntaxes, s) || slices.Contains(hostSyntaxes, s) && inside && noSheet(pairs(object)["files"])
			}):
			case key == "plugins" && every(value, func(string) bool { return true }):
				all, _ := texts(value)
				ownPlugin = ownPlugin || slices.ContainsFunc(all, local)
			case inside:
				keys = append(keys, "overrides."+key)
			case key == "overrides" && value.Kind == yaml.SequenceNode && !slices.ContainsFunc(value.Content, func(o *yaml.Node) bool { return o.Kind != yaml.MappingNode }):
				for _, o := range value.Content {
					walk(o, true)
				}
			case key == "defaultSeverity" && every(value, func(s string) bool { return s == "error" || s == "warning" }):
			// Others are taken from a package or a file beside it, which goesBeyond says.
			case key == "extends", slices.Contains(reporting, key):
			default:
				keys = append(keys, key)
			}
		}
	}
	walk(doc, false)
	slices.Sort(keys)
	return slices.Compact(keys), ownPlugin
}

var (
	// sheetSyntaxes read style sheets; hostSyntaxes read the styles inside files of another language.
	sheetSyntaxes = []string{"postcss-less", "postcss-scss"}
	hostSyntaxes  = []string{"postcss-html", "postcss-styled-syntax"}
	// hostPattern is a files pattern that names only files of another language.
	hostPattern = regexp.MustCompile(`^[^!|]*\.(?:` + hostExtension + `|\{` + hostExtension + `(?:,` + hostExtension + `)*\})$`)
	// reporting keys change what is reported about disable comments, or name files that are not read, which is said
	// from the print.
	reporting = []string{"$schema", "allowEmptyInput", "cache", "configurationComment", "ignoreDisables", "ignoreFiles",
		"reportDescriptionlessDisables", "reportInvalidScopeDisables", "reportNeedlessDisables", "reportUnscopedDisables"}
)

const hostExtension = `(?:astro|cjs|cts|htm|html|js|jsx|markdown|md|mjs|mts|php|svelte|svg|ts|tsx|vue|xml)`

// noSheet says whether an override's files name no style sheet.
func noSheet(files *yaml.Node) bool {
	return files != nil && every(files, hostPattern.MatchString)
}

// writtenOut is a config as one object written out whole: JSON, YAML, or a JavaScript module that exports an object of
// literals, which YAML reads too. It answers nothing where there is more to it than that.
func writtenOut(name, text string) *yaml.Node {
	ext := path.Ext(name)
	script := ext == ".js" || ext == ".mjs" || ext == ".cjs"
	if script {
		m := exported.FindStringSubmatch(noted.ReplaceAllString(text, "$1"))
		if m == nil {
			return nil
		}
		text = m[1]
	}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode || script && !literal(doc.Content[0]) {
		return nil
	}
	return doc.Content[0]
}

var (
	// noted is a text, kept, or a comment, dropped.
	noted    = regexp.MustCompile(`("(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*')|//[^\n]*|(?s:/\*.*?\*/)`)
	exported = regexp.MustCompile(`(?s)^\s*(?:export\s+default\b|module\s*\.\s*exports\s*=)\s*(\{.*\})\s*;?\s*$`)
)

// literal says whether nothing under a node is a name, a call or a shorthand, which YAML reads as a bare text or nothing.
func literal(n *yaml.Node) bool {
	switch n.Kind {
	case yaml.ScalarNode:
		return n.Style != 0 || n.Tag == "!!bool" || n.Tag == "!!int" || n.Tag == "!!float" || n.Tag == "!!null" && n.Value != ""
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if !literal(n.Content[i+1]) {
				return false
			}
		}
		return true
	case yaml.SequenceNode:
		return !slices.ContainsFunc(n.Content, func(c *yaml.Node) bool { return !literal(c) })
	}
	return false
}

// pairs is each key of an object with its value.
func pairs(n *yaml.Node) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		out[n.Content[i].Value] = n.Content[i+1]
	}
	return out
}

// texts is a value that is a text or a list of them.
func texts(n *yaml.Node) ([]string, bool) {
	list := []*yaml.Node{n}
	if n.Kind == yaml.SequenceNode {
		list = n.Content
	}
	out := []string{}
	for _, one := range list {
		if one.Kind != yaml.ScalarNode || one.Tag != "!!str" {
			return nil, false
		}
		out = append(out, one.Value)
	}
	return out, true
}

// every says whether a value is a text or a list of texts that ok takes.
func every(n *yaml.Node, ok func(string) bool) bool {
	all, listed := texts(n)
	return listed && !slices.ContainsFunc(all, func(s string) bool { return !ok(s) })
}

// local says whether a plugin is named as a file, which may register a rule under any prefix.
func local(name string) bool { return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") }
