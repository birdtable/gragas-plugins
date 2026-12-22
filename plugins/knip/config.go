package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"path"
	"slices"
	"strconv"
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
	at := "/config/0/data/text"
	root, err := object(c.Data.Raw())
	if err != nil {
		return s, plugin.Refusedf(at, "the config %q is not one JSON object: %v", c.Path, err)
	}
	if why := reaches(root); why != "" {
		return s, plugin.Refusedf(at, "the config %q reaches beyond its one file: %s", c.Path, why)
	}
	if err := json.Unmarshal(c.Data.Raw(), &s); err != nil {
		return s, plugin.Refusedf(at, "the config %q says its rules, include or exclude in a shape knip does not take: %v", c.Path, err)
	}
	for _, name := range sortedKeys(s.Rules) {
		if !slices.Contains(issueTypes, name) || !slices.Contains([]string{"error", "warn", "off"}, s.Rules[name]) {
			return s, plugin.Refusedf(at, "the config %q has the rule %q set to %q: a rule is an issue type set to error, warn or off", c.Path, name, s.Rules[name])
		}
	}
	for _, name := range slices.Concat(s.Include, s.Exclude) {
		if !slices.Contains(issueTypes, name) {
			return s, plugin.Refusedf(at, "the config %q includes or excludes %q, which is no issue type of knip", c.Path, name)
		}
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

// reaches is why a config names code or a file outside the project, "" when it does not: a preprocessor or a custom
// reporter is a module knip loads, and a pattern that is absolute or climbs out leaves the folder knip runs in.
func reaches(root map[string]any) string {
	for _, key := range []string{"preprocessor", "reporter", "tsConfig"} {
		if _, ok := root[key]; ok {
			return "it sets " + key + ", a file knip loads that the plan does not place"
		}
	}
	if why := outside(root, ""); why != "" {
		return why
	}
	workspaces, _ := root["workspaces"].(map[string]any)
	for _, name := range sortedKeys(workspaces) {
		w, _ := workspaces[name].(map[string]any)
		if why := outside(w, "workspaces."+name+"."); why != "" {
			return why
		}
	}
	return ""
}

// outside is why an entry, project or paths pattern of one mapping leaves the project.
func outside(m map[string]any, at string) string {
	for _, key := range []string{"entry", "project", "paths"} {
		for _, s := range texts(m[key]) {
			p := strings.TrimPrefix(s, "!")
			if strings.HasPrefix(p, "/") || slices.Contains(strings.Split(p, "/"), "..") {
				return at + key + " names " + strconv.Quote(s) + ", which is outside the project"
			}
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
func (s settings) reported() map[string]bool {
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
	for _, t := range issueTypes {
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
