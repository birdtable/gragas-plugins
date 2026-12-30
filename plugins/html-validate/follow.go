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
	for key, value := range pairs(doc) {
		switch {
		case key == "$schema", key == "root", key == "rules" && value.Kind == yaml.MappingNode:
		case key == "extends" && every(value, func(s string) bool {
			return strings.HasPrefix(s, "html-validate:") || placedFrom(name, s)
		}):
		// an empty list takes every element away
		case key == "elements" && !(value.Kind == yaml.SequenceNode && len(value.Content) == 0) &&
			every(value, func(s string) bool { return s == "html5" || placedFrom(name, s) }):
		case key == "plugins" && every(value, func(string) bool { return true }):
			all, _ := texts(value)
			ownPlugin = ownPlugin || slices.ContainsFunc(all, local)
		case key == "transform" && value.Kind == yaml.MappingNode && transforms(value):
		default:
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	return keys, ownPlugin
}

// placedFrom says whether what the config named name takes as from is a placed file of this project: its whole path
// from the project's folder, so another project's is not.
func placedFrom(name, from string) bool {
	return strings.HasPrefix(from, ".") && strings.HasPrefix(path.Join(path.Dir(name), from), presetsDir+"/")
}

// transforms says whether each transform is one of html-validate's own packages.
func transforms(n *yaml.Node) bool {
	for _, value := range pairs(n) {
		if !every(value, func(s string) bool { return strings.HasPrefix(s, "html-validate-") }) {
			return false
		}
	}
	return true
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
