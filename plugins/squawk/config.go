package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The config the plan places when the project names none, so the run always names its config and squawk never looks
// up the folders above for a .squawk.toml.
const (
	defaultName = ".squawk.toml"
	defaultText = "# Placed by the plugin: the project names no squawk config, so the run reads squawk's default rules.\n"
)

// settings is what the plugin reads of a squawk config. name is its path in the scratch folder; text is placed there
// when the project named none.
type settings struct {
	name, text         string
	included, excluded map[string]bool
	// writesIncluded and writesExcluded say that the config has the list, empty or not.
	writesIncluded, writesExcluded bool
}

// expand is a rule name and, for an alias, the rules it stands for.
func expand(name string) []string {
	if name == alias {
		return aliased
	}
	return []string{name}
}

func known(name string) bool {
	return name == alias || slices.Contains(defaultRules, name) || slices.Contains(optInRules, name)
}

// canonical is a rule name as squawk reports it: it reads prefer-timestamptz as prefer-timestamp-tz.
func canonical(name string) string {
	if name == "prefer-timestamptz" {
		return "prefer-timestamp-tz"
	}
	return name
}

// readConfig finds the TOML config of the request and reads it. squawk reads one. A key the plugin does not read is
// refused by name, since it may change what a rule reports (pg_version, assume_in_transaction), and a config that names
// excluded_paths is refused, because squawk would skip a fixture it matches without a word.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{name: defaultName, text: defaultText, included: map[string]bool{}, excluded: map[string]bool{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return settings{}, plugin.Refusedf("/config/1/path", "squawk reads one config, and %s is a second beside %s", config[1].Path, config[0].Path)
	}
	c := config[0]
	switch {
	case strings.ContainsAny(c.Path, "{}"):
		return settings{}, plugin.Refusedf("/config/0/path", "%s holds a brace, which the run's argument cannot carry: rename the config", c.Path)
	case !strings.EqualFold(path.Ext(c.Path), ".toml"):
		return settings{}, plugin.Refusedf("/config/0/path", "squawk reads one TOML config, and %s is not one", c.Path)
	case c.Data == nil:
		return settings{}, plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
	}
	var keys map[string]any
	if err := toml.Unmarshal([]byte(c.Data.Text()), &keys); err != nil {
		return settings{}, plugin.Refusedf("/config/0/data", "%s is not a squawk config: %v", c.Path, err)
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if k != "included_rules" && k != "excluded_rules" && k != "excluded_paths" {
			return settings{}, plugin.Refusedf("/config/0/data", "%s names %q, a key the plugin does not read and that may change what a rule reports: it serves included_rules and excluded_rules", c.Path, k)
		}
	}
	var doc struct {
		Included []string `toml:"included_rules"`
		Excluded []string `toml:"excluded_rules"`
		Paths    []string `toml:"excluded_paths"`
	}
	if err := toml.Unmarshal([]byte(c.Data.Text()), &doc); err != nil {
		return settings{}, plugin.Refusedf("/config/0/data", "%s is not a squawk config: %v", c.Path, err)
	}
	if len(doc.Paths) > 0 {
		return settings{}, plugin.Refusedf("/config/0/data", "%s names excluded_paths, and squawk skips a file they match without saying so: the plugin serves a config without them", c.Path)
	}
	for _, list := range []struct {
		key   string
		names []string
		into  map[string]bool
	}{{"included_rules", doc.Included, s.included}, {"excluded_rules", doc.Excluded, s.excluded}} {
		for i, n := range list.names {
			n = canonical(n)
			if n == unusedIgnore {
				return settings{}, plugin.Refusedf("/config/0/data", "%s: %s[%d] names %q, which squawk 2.75.0 prints and no config can name", c.Path, list.key, i, n)
			}
			if !known(n) {
				return settings{}, plugin.Refusedf("/config/0/data", "%s: %s[%d] names %q, which is no rule of squawk 2.75.0", c.Path, list.key, i, n)
			}
			for _, r := range expand(n) {
				list.into[r] = true
			}
		}
	}
	_, s.writesIncluded = keys["included_rules"]
	_, s.writesExcluded = keys["excluded_rules"]
	s.name, s.text = c.Path, ""
	return s, nil
}

// array is names as a TOML array, for the built file.
func array(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return "[" + strings.Join(q, ", ") + "]"
}
