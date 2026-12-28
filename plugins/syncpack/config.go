package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configNames are the config files read: syncpack's JSON forms and the built file's own name, which the read-back hands in.
// Its other forms are code or YAML.
var configNames = []string{".syncpackrc", ".syncpackrc.json", presetName}

// readConfig refuses a config the plugin cannot read as one JSON object from the one file, or that holds a key the
// allowlist does not take. No config is syncpack's defaults.
func readConfig(config []wire.Config) (settings, error) {
	var s settings
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return s, plugin.Refusedf("/config/1", "syncpack reads one config, and this project has %d: %s and %s", len(config), config[0].Path, config[1].Path)
	}
	c := config[0]
	if !slices.Contains(configNames, path.Base(c.Path)) {
		return s, plugin.Refusedf("/config/0", "%q is not read: this plugin reads syncpack's config as JSON, in %s", c.Path, strings.Join(configNames, " or "))
	}
	if c.Data == nil {
		return s, plugin.Refusedf("/config/0", "the file %s was not given", c.Path)
	}
	return read("/config/0/data/text", c.Path, c.Data.Raw())
}

// read is one config file's content against the allowlist, the refusal pointing at at.
func read(at, name string, data []byte) (settings, error) {
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil || root == nil {
		return settings{}, plugin.Refusedf(at, "the config %q is not one JSON object", name)
	}
	s, why := allowed(root)
	if why != "" {
		return s, plugin.Refusedf(at, "the config %q %s", name, why)
	}
	return s, nil
}

// outside is whether a pattern can name a file above or away from the folder of the run.
func outside(p string) bool {
	p = strings.ReplaceAll(strings.TrimPrefix(p, "!"), `\`, "/")
	// A drive letter is an absolute path on some systems.
	return strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':') || slices.Contains(strings.FieldsFunc(p, func(r rune) bool {
		return strings.ContainsRune("/{},", r)
	}), "..")
}
