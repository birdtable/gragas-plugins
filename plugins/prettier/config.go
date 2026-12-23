package main

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
	"go.yaml.in/yaml/v3"
)

// served are the options a config may set: how Prettier writes code. Every other key is refused by name, since one can
// leave code unlooked at (rangeStart, requirePragma, checkIgnorePragma), load code (plugins) or change how a file is
// read (parser).
var served = []string{
	"arrowParens", "bracketSameLine", "bracketSpacing", "embeddedLanguageFormatting", "endOfLine",
	"experimentalOperatorPosition", "experimentalTernaries", "htmlWhitespaceSensitivity", "jsxSingleQuote",
	"objectWrap", "printWidth", "proseWrap", "quoteProps", "semi", "singleAttributePerLine", "singleQuote", "tabWidth",
	"trailingComma", "useTabs", "vueIndentScriptAndStyle",
}

// configName is the config the plugin writes for Prettier: what it read and judged, never the project's file.
const configName = "gragas-prettier.json"

// readConfig is the JSON text handed to Prettier, empty for a project with no options.
func readConfig(config []wire.Config) (string, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return "", err
	}
	if len(config) == 0 {
		return "", nil
	}
	if len(config) > 1 {
		return "", plugin.Refusedf("/config/1/path", "the plugin reads one Prettier config, and %s is a second beside %s", config[1].Path, config[0].Path)
	}
	c := config[0]
	if path.Dir(c.Path) != "." {
		return "", plugin.Refusedf("/config/0/path", "%s is below the project's root, and the plugin serves one config at the root", c.Path)
	}
	var unmarshal func([]byte, any) error
	switch c.Path {
	case ".prettierrc", ".prettierrc.yaml", ".prettierrc.yml":
		unmarshal = yaml.Unmarshal // JSON is YAML too.
	case ".prettierrc.json", "package.json":
		unmarshal = json.Unmarshal
	case ".prettierrc.toml":
		unmarshal = toml.Unmarshal
	default:
		return "", plugin.Refusedf("/config/0/path", "%s is not a config the plugin reads: it reads .prettierrc, .prettierrc.{json,yaml,yml,toml} and package.json, and never runs a config that is code", c.Path)
	}
	if c.Data == nil {
		return "", plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
	}
	var keys map[string]any
	if err := unmarshal([]byte(c.Data.Text()), &keys); err != nil {
		return "", plugin.Refusedf("/config/0/data", "%s is not a Prettier config: %v", c.Path, err)
	}
	if c.Path == "package.json" {
		v, ok := keys["prettier"]
		if !ok {
			return "", nil
		}
		if keys, ok = v.(map[string]any); !ok {
			return "", plugin.Refusedf("/config/0/data", "the prettier key of %s is not an object: a shared config is a package's code, which the plugin does not load", c.Path)
		}
	}
	delete(keys, "$schema")
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if k == "overrides" {
			if err := overrides(c.Path, keys[k]); err != nil {
				return "", err
			}
			continue
		}
		if err := option(c.Path, k, keys[k]); err != nil {
			return "", err
		}
	}
	if len(keys) == 0 {
		return "", nil
	}
	out, err := json.Marshal(keys)
	if err != nil {
		return "", plugin.Refusedf("/config/0/data", "%s is not a Prettier config: %v", c.Path, err)
	}
	return string(out) + "\n", nil
}

func option(file, key string, value any) error {
	if !slices.Contains(served, key) {
		return plugin.Refusedf("/config/0/data", "%s names %q, a key the plugin does not serve: it serves %s and overrides", file, key, strings.Join(served, ", "))
	}
	switch value.(type) {
	case bool, string, int, int64, float64:
		return nil
	}
	return plugin.Refusedf("/config/0/data", "%s: %s is not a plain value", file, key)
}

// overrides holds each entry to files, excludeFiles and the served options.
func overrides(file string, v any) error {
	bad := func() error {
		return plugin.Refusedf("/config/0/data", "%s: overrides is a list of objects with files, excludeFiles and options", file)
	}
	list, ok := v.([]any)
	if !ok {
		return bad()
	}
	for _, e := range list {
		m, ok := e.(map[string]any)
		if !ok || m["files"] == nil {
			return bad()
		}
		for k, v := range m {
			switch k {
			case "files", "excludeFiles":
			case "options":
				opts, ok := v.(map[string]any)
				if !ok {
					return bad()
				}
				for _, k := range slices.Sorted(maps.Keys(opts)) {
					if err := option(file, k, opts[k]); err != nil {
						return err
					}
				}
			default:
				return bad()
			}
		}
	}
	return nil
}
