package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configNames are the config names the plugin reads: jscpd's own and the preset's.
var configNames = []string{".jscpd.json", presetName}

// optionKeys are the settings that shape what counts as a clone. The entry carries them as its options and the preset
// writes them.
var optionKeys = []string{
	"crossFormats", "followSymlinks", "formatsExts", "formatsNames", "ignore", "ignoreAnnotations",
	"ignoreCase", "ignoreIdentifiers", "ignoreLiterals", "ignorePattern", "kind", "maxGapLines",
	"minLines", "minNodes", "minTokens", "mode", "similarity", "skipIsolated", "skipLocal",
}

// unread is why a setting that leaves a file unread is refused: jscpd says nothing of the file, so it would pass.
const unread = "it takes files out of the check without a word"

// outputKeys say only how jscpd reports. The run sets its own reporter and folder over them.
var outputKeys = []string{"absolute", "noColors", "noTips", "output", "reportName", "reporters", "silent"}

// refusedKeys are the settings the plugin does not take, each with why. Any other key is refused too: jscpd only warns
// about a key it does not know, so a misspelt one would pass.
var refusedKeys = map[string]string{
	"baseline": "it hides clones", "baselineFromRef": "it hides clones", "changed": "it hides clones",
	"changedOnly": "it takes files out of the check", "updateBaseline": "it writes the project's files",
	"path": "it picks the files, which the run does", "pattern": "it takes files out of the check",
	"exitCode": "gragas decides what fails", "threshold": "gragas decides what fails",
	"failOnNewClones": "gragas decides what fails", "failOnEmpty": "gragas decides what fails",
	"blame": "it runs git", "semantic": "it sends code to a model, or downloads one",
	"format": unread, "maxLines": unread, "maxSize": unread,
}

// settings is what the plugin reads of the project's config.
type settings struct {
	name    string // the one config's path, "" where there is none or two, and the run places its own
	options map[string]any
}

// readConfig reads the request's config: none, one JSON file, or the preset and one of the project's own, whose
// settings lie over the preset's.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{options: map[string]any{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) > 2 {
		return s, plugin.Refusedf("/config/2/path", "the plugin reads the preset and one config of the project's, and %s is a third", config[2].Path)
	}
	order := []int{0, 1}[:len(config)]
	if len(config) == 2 {
		switch {
		case config[1].Path == presetName && config[0].Path != presetName:
			order = []int{1, 0}
		case config[0].Path != presetName || config[1].Path == presetName:
			return s, plugin.Refusedf("/config/1/path", "the plugin reads one config of the project's beside %s, and %s and %s are two", presetName, config[0].Path, config[1].Path)
		}
	}
	for _, i := range order {
		if err := s.lay(i, config[i]); err != nil {
			return s, err
		}
	}
	if len(config) == 1 {
		s.name = config[0].Path
	}
	return s, nil
}

// lay reads the config at index i over what is read so far.
func (s *settings) lay(i int, c wire.Config) error {
	at, data := fmt.Sprintf("/config/%d/path", i), fmt.Sprintf("/config/%d/data", i)
	if !slices.Contains(configNames, c.Path) {
		return plugin.Refusedf(at, "%s is not a jscpd config the plugin reads: %v", c.Path, configNames)
	}
	if c.Data == nil {
		return plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB), and a jscpd config is not that long", c.Path)
	}
	keys, ok := object(c.Data.Data)
	if !ok {
		return plugin.Refusedf(data, "the config is not one JSON object, so jscpd would not load it")
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		switch why, no := refusedKeys[k]; {
		case no:
			return plugin.Refusedf(data, "%s is refused: %s", k, why)
		case slices.Contains(outputKeys, k):
		case !slices.Contains(optionKeys, k):
			return plugin.Refusedf(data, "%s is a key the plugin does not know", k)
		default:
			s.options[k] = keys[k]
		}
	}
	return nil
}

// object is data as one JSON object, with its numbers as written.
func object(data []byte) (map[string]any, bool) {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	var keys map[string]any
	if err := d.Decode(&keys); err != nil || keys == nil {
		return nil, false
	}
	_, err := d.Token()
	return keys, err == io.EOF
}
