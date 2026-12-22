package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refusedAt is the pointer of a refusal by a config's content: the data of the config entry, so gragas can say which
// file of the project held it.
const refusedAt = "/config/0/data/text"

// refuseReachingConfig refuses a config whose content reaches beyond its one file: an extends of a file path (a run
// places only the config, so the base it names is not there), a references list (each entry is another project), or a
// compiler plugin (a language-service plugin is code the run would load). An extends of a package name is the wiring
// the plugin writes itself and is let through. Comments and trailing commas are read past (plain); a config that is no
// JSON even so is not read here: tsc reads it, and says what it finds. A config read follows the bases beside the config instead: see closure.
func refuseReachingConfig(config []wire.Config) error {
	for i, f := range config {
		if f.Data == nil {
			continue
		}
		at := fmt.Sprintf("/config/%d/data/text", i)
		paths, err := extendedPaths(at, f.Path, f.Data.Raw())
		if err != nil {
			return err
		}
		if len(paths) > 0 {
			return plugin.Refusedf(at, "the config file %q reaches beyond its one file: it extends %q, and the plan places only the config", f.Path, paths[0])
		}
	}
	return nil
}

// extendedPaths are the file paths the config named name extends, the ones that start with . or /. It refuses the
// references list and the compiler plugins, whichever file holds them.
func extendedPaths(at, name string, data []byte) ([]string, error) {
	var cfg struct {
		Extends         json.RawMessage `json:"extends"`
		References      json.RawMessage `json:"references"`
		CompilerOptions struct {
			Plugins json.RawMessage `json:"plugins"`
		} `json:"compilerOptions"`
	}
	if json.Unmarshal(plain(data), &cfg) != nil {
		return nil, nil
	}
	var one string
	var many, paths []string
	if json.Unmarshal(cfg.Extends, &one) == nil {
		many = []string{one}
	} else {
		_ = json.Unmarshal(cfg.Extends, &many)
	}
	for _, e := range many {
		if strings.HasPrefix(e, ".") || strings.HasPrefix(e, "/") {
			paths = append(paths, e)
		}
	}
	if len(cfg.References) > 0 && string(cfg.References) != "null" {
		return nil, plugin.Refusedf(at, "the config file %q reaches beyond its one file: it references other projects, and the plan places only the config", name)
	}
	if len(cfg.CompilerOptions.Plugins) > 0 && string(cfg.CompilerOptions.Plugins) != "null" {
		return nil, plugin.Refusedf(at, "the config file %q names compiler plugins, which are code the run would load", name)
	}
	return paths, nil
}
