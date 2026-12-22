package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// shownOrHarmless are the top keys of a printed config that an entry states, or that hide no finding of a rule: the
// report* keys and ignoreDisables only add findings, and a file left unread or an option refused ends a run as not run.
var shownOrHarmless = []string{
	"$schema", "_pluginFunctions", "_processorFunctions", "allowEmptyInput", "cache", "cacheLocation", "cacheStrategy",
	"computeEditInfo", "customSyntax", "defaultSeverity", "extends", "formatter", "ignoreDisables", "ignoreFiles",
	"maxWarnings", "overrides", "pluginFunctions", "plugins", "quietDeprecationWarnings", "reportDescriptionlessDisables",
	"reportInvalidScopeDisables", "reportNeedlessDisables", "reportUnscopedDisables", "rules", "validate",
}

// hiding refuses the first top key of the printed config that hides a finding or changes what the rules read, and
// stands in no entry. quiet and fix do nothing when false.
func hiding(printed []byte, at string) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(printed, &doc); err != nil {
		return plugin.Unreadablef("/have", "Stylelint printed no config: %v", err)
	}
	for _, key := range slices.Sorted(maps.Keys(doc)) {
		switch {
		case slices.Contains(shownOrHarmless, key):
		case (key == "quiet" || key == "fix") && string(doc[key]) == "false":
		default:
			return plugin.Refusedf(at, "the config sets %s, which changes what Stylelint reports and stands in no entry", key)
		}
	}
	return nil
}

var (
	overridesWord = regexp.MustCompile(`\boverrides\b`)
	rulesKey      = regexp.MustCompile(`\brules\b["']?\s*:`)
	setsRules     = regexp.MustCompile(`\b(?:rules|extends)\b`)
)

// overridden refuses an override of the project's own config that sets rules: --print-config reads them as they apply
// to the .css probe and drops the rest. An override that only gives a syntax passes. JSON and YAML are read; of a
// JavaScript config only the text is, so it is refused where rules could stand in an override.
func overridden(name, text, at string) error {
	if ext := path.Ext(name); ext == ".js" || ext == ".mjs" || ext == ".cjs" {
		found := overridesWord.FindStringIndex(text)
		if found != nil && (setsRules.MatchString(text[found[1]:]) || len(rulesKey.FindAllString(text, 2)) > 1) {
			return plugin.Refusedf(at, "%s has overrides, and what they set cannot be read from JavaScript: only an override that gives a customSyntax is taken", name)
		}
		return nil
	}
	var doc struct {
		Overrides any `json:"overrides" yaml:"overrides"`
	}
	if json.Unmarshal([]byte(text), &doc) != nil {
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			return plugin.Refusedf(at, "%s is neither JSON nor YAML, so its overrides cannot be read", name)
		}
	}
	if doc.Overrides == nil {
		return nil
	}
	list, ok := doc.Overrides.([]any)
	if !ok {
		return plugin.Refusedf(at, "the overrides of %s are no list", name)
	}
	for _, one := range list {
		override, ok := one.(map[string]any)
		if !ok {
			return plugin.Refusedf(at, "one of the overrides of %s is no object", name)
		}
		if rules, ok := override["rules"].(map[string]any); ok && len(rules) > 0 {
			return plugin.Refusedf(at, "an override sets %s for some files, which no entry states", strings.Join(slices.Sorted(maps.Keys(rules)), ", "))
		}
		for _, key := range slices.Sorted(maps.Keys(override)) {
			if !slices.Contains([]string{"customSyntax", "files", "name", "plugins", "rules"}, key) {
				return plugin.Refusedf(at, "an override sets %s for some files, which no entry states", key)
			}
		}
	}
	return nil
}

// ownData is where the text of the one config stands in the request, and the text.
func ownData(config []wire.Config, name string) (string, string) {
	i := slices.IndexFunc(config, func(c wire.Config) bool { return c.Path == name })
	return fmt.Sprintf("/config/%d/data", i), config[i].Data.Text()
}
