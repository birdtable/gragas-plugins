package main

import (
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
)

// configNames are the config names the plugin reads: agnix's own and the built one.
var configNames = []string{".agnix.toml", presetName}

// The plugin reads a config by an allowlist of agnix 0.62.0's keys. In [rules] it takes the category keys,
// disabled_rules and severity. A key outside [rules] is one of neutralKeys or is refused.

// neutralKeys are the keys that cannot make the check pass a file it would fail, and why each cannot.
var neutralKeys = map[string]string{
	"ignore_inline_suppressions": "it only takes findings from comments, or keeps them",
	"locale":                     "it only changes the language of messages",
	"severity":                   "0.62.0 reports every level whatever it says",
}

var refusedKeys = map[string]string{
	"exclude":               "it takes files out of the check",
	"extend":                "it brings in a config the plugin has not read",
	"files":                 "it takes files out of the check or changes which rules read them",
	"max_files_to_validate": "it stops the check early",
	"mcp_protocol_version":  "it changes what the rules expect",
	"overrides":             "it gives some files other rules, and the entries are one set for every file",
	"spec_revisions":        "it changes what the rules expect",
	"target":                "it turns off the rules of other tools",
	"tool_versions":         "it changes what the rules expect",
	"tools":                 "it turns off the rules of other tools",
}

// neutralRuleKeys are keys of [rules] 0.62.0 reads and does nothing with.
var neutralRuleKeys = []string{"required_fields", "roo_code", "tool_names"}

// otherRuleKeys are keys of [rules] that turn checks off without a list of their rules: true is their default and
// is taken, false is refused.
var otherRuleKeys = []string{"frontmatter_validation", "generic_instructions", "import_references", "xml_balance"}

// categories are the keys of [rules] that rules.txt names.
var categories = func() map[string]bool {
	out := map[string]bool{}
	for _, r := range rules {
		for _, c := range r.categories {
			out[c] = true
		}
	}
	return out
}()

// settings is what the plugin reads of the project's config.
type settings struct {
	name     string // the config's path, "" where there is none
	off      map[string]bool
	disabled map[string]bool
	severity map[string]string
}

// enabled is whether the config leaves the rule on.
func (s settings) enabled(id string) bool {
	return !s.disabled[id] && !slices.ContainsFunc(rules[id].categories, func(c string) bool { return s.off[c] })
}

// readConfig reads the request's config: none, or one TOML file.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{off: map[string]bool{}, disabled: map[string]bool{}, severity: map[string]string{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return s, plugin.Refusedf("/config/1/path", "the plugin reads one config, and %s is a second", config[1].Path)
	}
	c := config[0]
	s.name = path.Clean(c.Path)
	if !slices.Contains(configNames, s.name) {
		return s, plugin.Refusedf("/config/0/path", "%s is not an agnix config the plugin reads: %v", c.Path, configNames)
	}
	if c.Data == nil {
		return s, plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), and an agnix config is not that long", c.Path)
	}
	keys := map[string]any{}
	if err := toml.Unmarshal(c.Data.Data, &keys); err != nil {
		return s, refused("the config does not parse as TOML, so agnix would not load it: %v", err)
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if why, no := refusedKeys[k]; no {
			return s, refused("%s is set, and %s", k, why)
		}
		if _, neutral := neutralKeys[k]; neutral {
			continue
		}
		table, ok := keys[k].(map[string]any)
		if k != "rules" || !ok {
			return s, refused("%s is no key the plugin knows, so it cannot tell what it does to the check", k)
		}
		if err := s.readRules(table); err != nil {
			return s, err
		}
	}
	return s, nil
}

func refused(format string, args ...any) error {
	return plugin.Refusedf("/config/0/data", format, args...)
}

func (s *settings) readRules(table map[string]any) error {
	for _, k := range slices.Sorted(maps.Keys(table)) {
		v := table[k]
		on, isBool := v.(bool)
		switch {
		case k == "disabled_rules":
			list, ok := v.([]any)
			if !ok {
				return refused("rules.disabled_rules is not a list")
			}
			for _, item := range list {
				id, _ := item.(string)
				if _, known := rules[id]; !known {
					return refused("rules.disabled_rules names %v, which is no rule of agnix 0.62.0", item)
				}
				s.disabled[id] = true
			}
		case k == "severity":
			levels, ok := v.(map[string]any)
			if !ok {
				return refused("rules.severity is not a table")
			}
			for _, id := range slices.Sorted(maps.Keys(levels)) {
				level, _ := levels[id].(string)
				if _, known := rules[id]; !known {
					return refused("rules.severity names %s, which is no rule of agnix 0.62.0", id)
				}
				if level != "Error" && level != "Warning" && level != "Info" {
					return refused("rules.severity.%s is %v, and a level is Error, Warning or Info", id, levels[id])
				}
				s.severity[id] = level
			}
		case slices.Contains(neutralRuleKeys, k):
		case categories[k] && isBool:
			s.off[k] = !on
		case slices.Contains(otherRuleKeys, k) && isBool && on:
		default:
			return refused("rules.%s is set in a way the plugin does not serve", k)
		}
	}
	return nil
}
