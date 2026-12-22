package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
)

// settings is what the plugin reads of the project's lychee config: the files the run names, in the order lychee
// merges them, and their keys merged in that order.
type settings struct {
	files []string
	keys  map[string]any
}

// refusedKeys are the keys the plugin does not serve, and why.
var refusedKeys = [...]struct{ key, why string }{
	{"preprocess", "it runs a command over each file, which is code"},
	{"output", "it writes the report to a file, and the plugin reads it from the tool's output"},
	{"files_from", "it adds inputs the run did not name"},
}

// readConfig reads the request's config: none, one TOML file, or the preset and one TOML file of the project's own,
// whose keys lie over the preset's.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{keys: map[string]any{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) > 2 {
		return s, plugin.Refusedf("/config/2/path", "the plugin reads the preset and one config of the project's, and %s is a third", config[2].Path)
	}
	read := map[string]map[string]any{}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		data := fmt.Sprintf("/config/%d/data", i)
		p := path.Clean(c.Path)
		base := strings.ToLower(path.Base(p))
		if !strings.Contains(base, "lychee") || path.Ext(base) != ".toml" {
			return s, plugin.Refusedf(at, "%s is not a lychee config name, which holds lychee and ends in .toml", c.Path)
		}
		if c.Data == nil {
			return s, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB), and a lychee config is not that long", c.Path)
		}
		keys := map[string]any{}
		if err := toml.Unmarshal(c.Data.Data, &keys); err != nil {
			return s, plugin.Refusedf(data, "the config does not parse as TOML, so lychee would not load it: %v", err)
		}
		for _, r := range refusedKeys {
			if _, set := keys[r.key]; set {
				return s, plugin.Refusedf(data, "%s is set, and %s", r.key, r.why)
			}
		}
		read[p] = keys
		s.files = append(s.files, p)
	}
	if len(s.files) == 2 {
		if s.files[1] == presetName {
			slices.Reverse(s.files)
		}
		if s.files[0] != presetName {
			return s, plugin.Refusedf("/config/1/path", "the plugin reads one config of the project's beside %s, and %s and %s are two", presetName, s.files[0], s.files[1])
		}
	}
	for _, f := range s.files {
		maps.Copy(s.keys, read[f])
	}
	return s, nil
}
