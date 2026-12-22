package main

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configNames are the config files read: syncpack's JSON forms and the preset's own name, which the read-back hands in.
// Its other forms are code or YAML.
var configNames = []string{".syncpackrc", ".syncpackrc.json", presetName}

// readConfig refuses a config the plugin cannot read as one JSON object from the one file: two configs, another form,
// or a source pattern that leaves the project.
func readConfig(config []wire.Config) error {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return err
	}
	if len(config) == 0 {
		return nil
	}
	if len(config) > 1 {
		return plugin.Refusedf("/config/1", "syncpack reads one config, and this project has %d: %s and %s", len(config), config[0].Path, config[1].Path)
	}
	c := config[0]
	if !slices.Contains(configNames, path.Base(c.Path)) {
		return plugin.Refusedf("/config/0", "%q is not read: this plugin reads syncpack's config as JSON, in %s", c.Path, strings.Join(configNames, " or "))
	}
	if c.Data == nil {
		return plugin.Refusedf("/config/0", "the file %s was not given", c.Path)
	}
	at := "/config/0/data/text"
	var root map[string]json.RawMessage
	if err := json.Unmarshal(c.Data.Raw(), &root); err != nil || root == nil {
		return plugin.Refusedf(at, "the config %q is not one JSON object", c.Path)
	}
	raw, said := root["source"]
	if !said {
		return nil
	}
	var source []string
	if err := json.Unmarshal(raw, &source); err != nil {
		return plugin.Refusedf(at, "the config %q has a source that is not a list of patterns", c.Path)
	}
	for _, p := range source {
		if outside(p) {
			return plugin.Refusedf(at, "the config %q reaches beyond the project: source names %q", c.Path, p)
		}
	}
	return nil
}

// outside is whether a pattern can name a file above or away from the folder of the run.
func outside(p string) bool {
	p = strings.ReplaceAll(strings.TrimPrefix(p, "!"), `\`, "/")
	// A drive letter is an absolute path on some systems.
	return strings.HasPrefix(p, "/") || (len(p) > 1 && p[1] == ':') || slices.Contains(strings.FieldsFunc(p, func(r rune) bool {
		return strings.ContainsRune("/{},", r)
	}), "..")
}
