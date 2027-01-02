package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// saidOptions is the member an entry's options carry the config's options under, beside the rule's from: no attribute
// of a from has a dot in its name.
const saidOptions = "config.options"

// wholeGraph is the members of /summary/optionsUsed that leave the graph whole at any value: what the run was given,
// and how it reports.
var wholeGraph = []string{"args", "metrics", "outputTo", "outputType", "progress", "reporterOptions", "rulesFile"}

// defaultOptions is the value 18.9.0 prints for an option a config does not set. Any option not listed here and not in
// wholeGraph is carried whatever it holds, so one this plugin does not know is said, not hidden.
var defaultOptions = map[string]string{
	"cache": `false`, "combinedDependencies": `false`, "detectImportsInAmbientModules": `false`, "detectJSDocImports": `false`,
	"detectProcessBuiltinModuleCalls": `false`, "exoticRequireStrings": `[]`,
	"externalModuleResolutionStrategy": `"node_modules"`, "moduleSystems": `["amd","cjs","es6","tsd"]`,
	"preserveSymlinks": `false`, "skipAnalysisNotInRules": `false`, "tsPreCompilationDeps": `false`,
}

// builtValues is the options the built file sets, by the value it sets (builtOptions in build.go).
var builtValues = map[string]string{"tsPreCompilationDeps": `true`}

// asBuilt says whether the value is the one the built file sets for the option.
func asBuilt(name string, value json.RawMessage) bool {
	v, ok := builtValues[name]
	return ok && string(value) == v
}

// atDefault says whether the value is the option's default; the order of the module systems says nothing.
func atDefault(name string, value json.RawMessage) bool {
	var got any
	if json.Unmarshal(value, &got) != nil {
		return false
	}
	if list, ok := got.([]any); ok && name == "moduleSystems" {
		slices.SortFunc(list, func(a, b any) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
	}
	b, err := json.Marshal(got)
	return err == nil && string(b) == defaultOptions[name]
}

// Entries is the declarative read, with the options of the config that can leave part of the graph out said in every
// entry: none of those is refused. A value the built file sets is not one of them.
func (c Cruiser) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	resp, err := c.Plugin.Entries(req)
	if err != nil {
		return resp, err
	}
	for i := len(req.Have) - 1; i >= 0; i-- {
		if req.Have[i].Kind != wire.KindRun || req.Have[i].Stdout == nil {
			continue
		}
		var printed struct {
			Summary struct {
				OptionsUsed map[string]json.RawMessage `json:"optionsUsed"`
			} `json:"summary"`
		}
		where := fmt.Sprintf("/have/%d/stdout", i)
		if err := json.Unmarshal(req.Have[i].Stdout.Data, &printed); err != nil {
			return resp, plugin.Unreadablef(where, "the report's options do not read: %v", err)
		}
		// The tool's own baseDir is the folder it ran in, the scratch folder; a config can move it. A read-back may
		// name no scratch folder: it is then the folder of the config the run was given.
		ran := req.Scratch
		var rules string
		if ran == "" && json.Unmarshal(printed.Summary.OptionsUsed["rulesFile"], &rules) == nil {
			ran = path.Dir(rules)
		}
		said := map[string]json.RawMessage{}
		for name, v := range printed.Summary.OptionsUsed {
			var dir string
			if name == "baseDir" && json.Unmarshal(v, &dir) == nil && dir == ran {
				continue
			}
			if !slices.Contains(wholeGraph, name) && !atDefault(name, v) && !asBuilt(name, v) {
				said[name] = v
			}
		}
		if len(said) == 0 {
			return resp, nil
		}
		for n, e := range resp.Entries {
			options := map[string]any{}
			if len(e.Options) > 0 {
				if err := json.Unmarshal(e.Options, &options); err != nil {
					return resp, plugin.Unreadablef(where, "the from of %s is not an object: %v", e.Key, err)
				}
			}
			options[saidOptions] = said
			b, err := json.Marshal(options)
			if err != nil {
				return resp, err
			}
			resp.Entries[n].Options = wire.Value(b)
		}
		return resp, nil
	}
	return resp, nil
}
