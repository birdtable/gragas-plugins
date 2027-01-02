package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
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

// presetName is the file build writes, and presetAt where gragas places it.
const presetName = "prettier.json"

const presetAt = ".gragas/presets/prettier/" + presetName

// scriptName is the file of the run in CI, which build writes beside prettier.json.
const scriptName = "run.mjs"

const scriptAt = ".gragas/presets/prettier/" + scriptName

//go:embed run.mjs
var script string

// readConfig is the JSON text handed to Prettier, empty for a project with no options.
func readConfig(config []wire.Config) (string, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return "", err
	}
	var found []int
	for i, c := range config {
		// The placed script is no config. Changed, it could end every run 0, so it is held to its text.
		if c.Path == scriptName || c.Path == scriptAt {
			if c.Data == nil || c.Data.Text() != script {
				return "", plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s is not the script build writes", c.Path)
			}
			continue
		}
		if configures(c) {
			found = append(found, i)
		}
	}
	if len(found) == 0 {
		return "", nil
	}
	c := config[found[0]]
	if len(found) > 1 {
		second := config[found[1]]
		return "", plugin.Refusedf(fmt.Sprintf("/config/%d/path", found[1]), "the plugin reads one Prettier config, and %s is a second beside %s", second.Path, c.Path)
	}
	at := fmt.Sprintf("/config/%d", found[0])
	built := c.Path == presetName || c.Path == presetAt
	if !built && path.Dir(c.Path) != "." {
		return "", plugin.Refusedf(at+"/path", "%s is below the project's root, and the plugin serves one config at the root", c.Path)
	}
	var unmarshal func([]byte, any) error
	switch c.Path {
	case presetName, presetAt:
		unmarshal = json.Unmarshal
	case ".prettierrc", ".prettierrc.yaml", ".prettierrc.yml":
		unmarshal = yaml.Unmarshal // JSON is YAML too.
	case ".prettierrc.json", "package.json":
		unmarshal = json.Unmarshal
	case ".prettierrc.toml":
		unmarshal = toml.Unmarshal
	default:
		return "", plugin.Refusedf(at+"/path", "%s is not a config the plugin reads: it reads .prettierrc, .prettierrc.{json,yaml,yml,toml} and package.json, and never runs a config that is code", c.Path)
	}
	if c.Data == nil {
		return "", plugin.Refusedf(at+"/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
	}
	var keys map[string]any
	if err := unmarshal([]byte(c.Data.Text()), &keys); err != nil {
		return "", plugin.Refusedf(at+"/data", "%s is not a Prettier config: %v", c.Path, err)
	}
	if c.Path == "package.json" {
		v, ok := keys["prettier"]
		if !ok {
			return "", nil
		}
		if keys, ok = v.(map[string]any); !ok {
			return "", plugin.Refusedf(at+"/data", "the prettier key of %s is not an object: a shared config is a package's code, which the plugin does not load", c.Path)
		}
	}
	if err := judge(at+"/data", c.Path, keys); err != nil {
		return "", err
	}
	if len(keys) == 0 {
		return "", nil
	}
	out, err := json.Marshal(keys)
	if err != nil {
		return "", plugin.Refusedf(at+"/data", "%s is not a Prettier config: %v", c.Path, err)
	}
	return string(out) + "\n", nil
}

// judge holds a config's keys to the served ones, the refusal pointing at at. It takes $schema out of keys.
func judge(at, file string, keys map[string]any) error {
	delete(keys, "$schema")
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if k == "overrides" {
			if err := overrides(at, file, keys[k]); err != nil {
				return err
			}
			continue
		}
		if err := option(at, file, k, keys[k]); err != nil {
			return err
		}
	}
	return nil
}

// configures is whether c is a config of Prettier's. A package file with no "prettier" key is none: a Node project has
// one whatever it formats with. One that cannot be read counts, and is refused.
func configures(c wire.Config) bool {
	var unmarshal func([]byte, any) error
	switch path.Base(c.Path) {
	case "package.json":
		unmarshal = json.Unmarshal
	case "package.yaml":
		unmarshal = yaml.Unmarshal
	default:
		return true
	}
	var keys map[string]any
	if c.Data == nil || unmarshal([]byte(c.Data.Text()), &keys) != nil {
		return true
	}
	_, has := keys["prettier"]
	return has
}

func option(at, file, key string, value any) error {
	if !slices.Contains(served, key) {
		return plugin.Refusedf(at, "%s names %q, a key the plugin does not serve: it serves %s and overrides", file, key, strings.Join(served, ", "))
	}
	switch value.(type) {
	case bool, string, int, int64, float64:
		return nil
	}
	return plugin.Refusedf(at, "%s: %s is not a plain value", file, key)
}

// overrides holds each entry to files, excludeFiles and the served options.
func overrides(at, file string, v any) error {
	bad := func() error {
		return plugin.Refusedf(at, "%s: overrides is a list of objects with files, excludeFiles and options", file)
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
					if err := option(at, file, k, opts[k]); err != nil {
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
