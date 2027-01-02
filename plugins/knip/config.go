package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configNames are the config files this plugin reads. knip also loads knip.ts, knip.js and more, which are code, and
// knip.jsonc, which it reads with comments: none of them is read here.
var configNames = []string{".knip.json", "knip.json"}

// issueTypes are knip's issue types, in the order knip lists them. A report's member name is one of them, and so is
// an entry's key.
var issueTypes = []string{
	"files", "subpaths", "dependencies", "devDependencies", "optionalPeerDependencies", "unlisted", "binaries",
	"unresolved", "exports", "nsExports", "types", "nsTypes", "enumMembers", "namespaceMembers", "duplicates",
	"catalog", "catalogReferences", "cycles",
}

// offByDefault are the issue types knip reports only when the config asks for them.
var offByDefault = []string{"nsExports", "nsTypes", "cycles"}

// settings is the part of a knip config that says which issue types are reported, and how.
type settings struct {
	Rules   map[string]string `json:"rules"`
	Include []string          `json:"include"`
	Exclude []string          `json:"exclude"`
	// narrows is each entry's options: the keys of the config that say which files knip reads and how, so that a rule
	// never reads as on over the whole project while the config points it at a part. Empty when the config sets none.
	narrows wire.Value
}

// readConfig is the one config of a request: its index in the request is 0, its content is JSON, and it names nothing
// that is not in the file. No config is the tool's defaults. The refusal points at what was refused.
func readConfig(config []wire.Config) (settings, error) {
	var s settings
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return s, plugin.Refusedf("/config/1", "knip reads one config, and this project has %d: %s and %s", len(config), config[0].Path, config[1].Path)
	}
	c := config[0]
	if !slices.Contains(configNames, path.Base(c.Path)) {
		return s, plugin.Refusedf("/config/0", "%q is not read: this plugin reads knip's config as JSON, in %s", c.Path, strings.Join(configNames, " or "))
	}
	if c.Data == nil {
		return s, plugin.Refusedf("/config/0", "the file %s was not given", c.Path)
	}
	return read("/config/0/data/text", c.Path, c.Data.Raw())
}

// read is one config file's content against the allowlist, the refusal pointing at at.
func read(at, name string, data []byte) (settings, error) {
	var s settings
	root, err := object(data)
	if err != nil {
		return s, plugin.Refusedf(at, "the config %q is not one JSON object: %v", name, err)
	}
	if why := loads(root); why != "" {
		return s, plugin.Refusedf(at, "the config %q reaches beyond its one file: %s", name, why)
	}
	if why := allowed(root); why != "" {
		return s, plugin.Refusedf(at, "the config %q %s", name, why)
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return s, plugin.Refusedf(at, "the config %q says its rules, include or exclude in a shape knip does not take: %v", name, err)
	}
	for _, t := range sortedKeys(s.Rules) {
		if !slices.Contains(issueTypes, t) || !slices.Contains([]string{"error", "warn", "off"}, s.Rules[t]) {
			return s, plugin.Refusedf(at, "the config %q has the rule %q set to %q: a rule is an issue type set to error, warn or off", name, t, s.Rules[t])
		}
	}
	for _, t := range slices.Concat(s.Include, s.Exclude) {
		if !slices.Contains(issueTypes, t) {
			return s, plugin.Refusedf(at, "the config %q includes or excludes %q, which is no issue type of knip", name, t)
		}
	}
	by := map[string]any{}
	for key, v := range root {
		if !slices.Contains(additive, key) && !slices.Contains(rootOnly, key) {
			by[key] = v
		}
	}
	if len(by) > 0 {
		b, err := json.Marshal(map[string]any{"narrowed_by": by})
		if err != nil {
			return s, plugin.Bugf("the options of the config %q do not encode: %v", name, err)
		}
		s.narrows = b
	}
	return s, nil
}

// object is data as one JSON object with nothing after it.
func object(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var root map[string]any
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("there is more after the object")
	}
	if root == nil {
		return nil, fmt.Errorf("it is null")
	}
	return root, nil
}

// loads is why a config names code of its own, "" when it does not: a preprocessor or a custom reporter is a module
// knip loads.
func loads(root map[string]any) string {
	for _, key := range []string{"preprocessor", "reporter", "tsConfig"} {
		if _, ok := root[key]; ok {
			return "it sets " + key + ", a file knip loads that the plan does not place"
		}
	}
	return ""
}

// texts are the strings of a value: itself, the elements of a list, or those of a mapping's values.
func texts(v any) []string {
	switch v := v.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, texts(e)...)
		}
		return out
	case map[string]any:
		var out []string
		for _, k := range sortedKeys(v) {
			out = append(out, texts(v[k])...)
		}
		return out
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// reported is the set of issue types knip reports under s, by knip's own rule: a rule set to off and an excluded
// type are left out, an include list replaces the default set unless it holds only the two namespace types, which
// add to it, and dependencies takes its two kinds with it.
func (s settings) reported(version string) map[string]bool {
	exclude := slices.Clone(s.Exclude)
	for _, name := range sortedKeys(s.Rules) {
		if s.Rules[name] == "off" {
			exclude = append(exclude, name)
		}
	}
	include := slices.Clone(s.Include)
	withKinds := func(list []string) []string {
		if slices.Contains(list, "dependencies") {
			return append(list, "devDependencies", "optionalPeerDependencies")
		}
		return list
	}
	include, exclude = withKinds(include), withKinds(exclude)
	defaults := slices.DeleteFunc(slices.Clone(issueTypes), func(t string) bool { return slices.Contains(offByDefault, t) })
	addsOnly := !slices.ContainsFunc(include, func(t string) bool { return t != "nsExports" && t != "nsTypes" })
	if addsOnly {
		include = append(include, defaults...)
	}
	out := map[string]bool{}
	for _, t := range typesOf(version) {
		out[t] = slices.Contains(include, t) && !slices.Contains(exclude, t)
	}
	return out
}

// severity is how knip ranks an issue type under s: warn when the rule says so, and error otherwise. knip's own rule
// for cycles is warn.
func (s settings) severity(t string) wire.Severity {
	rule, said := s.Rules[t]
	if rule == "warn" || (!said && t == "cycles") {
		return wire.SeverityWarning
	}
	return wire.SeverityError
}
