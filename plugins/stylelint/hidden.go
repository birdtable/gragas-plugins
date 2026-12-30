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
	"$schema", "_pluginFunctions", "_processorFunctions", "allowEmptyInput", "cacheLocation", "cacheStrategy",
	"computeEditInfo", "customSyntax", "defaultSeverity", "extends", "formatter", packaged, "ignoreDisables", "ignoreFiles",
	"maxWarnings", "overrides", "pluginFunctions", "plugins", "quietDeprecationWarnings", "reportDescriptionlessDisables",
	"reportInvalidScopeDisables", "reportNeedlessDisables", "reportUnscopedDisables", "rules", "validate",
}

// hiding refuses the first top key of the printed config that hides a finding or changes what the rules read, and
// stands in no entry. quiet, fix and cache do nothing when false; a true cache makes a run write .stylelintcache in
// its working folder.
func hiding(printed []byte, at string) error {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(printed, &doc); err != nil {
		return plugin.Unreadablef("/have", "Stylelint printed no config: %v", err)
	}
	for _, key := range slices.Sorted(maps.Keys(doc)) {
		switch {
		case slices.Contains(shownOrHarmless, key):
		case (key == "quiet" || key == "fix" || key == "cache") && string(doc[key]) == "false":
		default:
			return plugin.Refusedf(at, "the config sets %s, which changes what Stylelint reports or writes and stands in no entry", key)
		}
	}
	return nil
}

// The text of a JavaScript config is not run, so what follows the word overrides is taken in one form alone: a list
// written in place, of objects that hold files, name and customSyntax, each a literal text or a list of them.
const (
	jsGap    = `(?:\s|//[^\n\r\x{2028}\x{2029}]*|/\*(?:[^*]|\*+[^*/])*\*+/)*`
	jsText   = `(?:"(?:[^"\\\n]|\\.)*"|'(?:[^'\\\n]|\\.)*'|\x60(?:[^\x60\\$]|\\.)*\x60)`
	jsTexts  = `\[` + jsGap + `(?:` + jsText + `(?:` + jsGap + `,` + jsGap + jsText + `)*(?:` + jsGap + `,)?` + jsGap + `)?\]`
	jsKey    = `(?:files|name|customSyntax|"(?:files|name|customSyntax)"|'(?:files|name|customSyntax)')`
	jsProp   = jsKey + jsGap + `:` + jsGap + `(?:` + jsText + `|` + jsTexts + `)`
	jsObject = `\{` + jsGap + `(?:` + jsProp + `(?:` + jsGap + `,` + jsGap + jsProp + `)*(?:` + jsGap + `,)?` + jsGap + `)?\}`
	jsList   = `\[` + jsGap + `(?:` + jsObject + `(?:` + jsGap + `,` + jsGap + jsObject + `)*(?:` + jsGap + `,)?` + jsGap + `)?\]`
)

var (
	overridesWord = regexp.MustCompile(`\boverrides\b`)
	syntaxAlone   = regexp.MustCompile(`^["']?` + jsGap + `:` + jsGap + jsList + jsGap + `[,}]`)
	// A rule's own name may end in the word, as declaration-block-no-shorthand-property-overrides does. A whole quoted
	// name that ends in -overrides is not the key.
	quotedName = regexp.MustCompile(`"[\w@/-]*-overrides"|'[\w@/-]*-overrides'`)
)

// inName reports whether the word that ends at end is the end of one of names, each a quoted name's place.
func inName(end int, names [][]int) bool {
	return slices.ContainsFunc(names, func(name []int) bool { return name[1] == end+1 })
}

// overridden refuses an override of the project's own config that sets more than a syntax: --print-config reads the
// rules as they apply to the .css probe and drops the rest. JSON and YAML are read; of a JavaScript config only the
// text is, so every place the word overrides stands must give a list that sets no more.
func overridden(name, text, at string) error {
	if ext := path.Ext(name); ext == ".js" || ext == ".mjs" || ext == ".cjs" {
		names := quotedName.FindAllStringIndex(text, -1)
		for _, found := range overridesWord.FindAllStringIndex(text, -1) {
			if !inName(found[1], names) && !syntaxAlone.MatchString(text[found[1]:]) {
				return plugin.Refusedf(at, "%s has overrides that cannot be read from JavaScript: only a list written in place is taken, of objects that give files, name and customSyntax as literal text", name)
			}
		}
		return nil
	}
	doc, ok := readDoc(text)
	if !ok {
		return plugin.Refusedf(at, "%s is neither JSON nor YAML, so its overrides cannot be read", name)
	}
	if doc["overrides"] == nil {
		return nil
	}
	list, ok := doc["overrides"].([]any)
	if !ok {
		return plugin.Refusedf(at, "the overrides of %s are no list", name)
	}
	for _, one := range list {
		override, ok := one.(map[string]any)
		if !ok {
			return plugin.Refusedf(at, "one of the overrides of %s is no object", name)
		}
		rules, ok := override["rules"].(map[string]any)
		if !ok && override["rules"] != nil {
			return plugin.Refusedf(at, "the rules of one of the overrides of %s cannot be read", name)
		}
		if len(rules) > 0 {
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

// readDoc reads a JSON or YAML config. A map keeps a key's case: a struct would take "Overrides" for "overrides".
func readDoc(text string) (map[string]any, bool) {
	var doc map[string]any
	if json.Unmarshal([]byte(text), &doc) != nil && yaml.Unmarshal([]byte(text), &doc) != nil {
		return nil, false
	}
	return doc, true
}

// ownData is where the text of the one config stands in the request, and the text.
func ownData(config []wire.Config, name string) (string, string) {
	i := slices.IndexFunc(config, func(c wire.Config) bool { return c.Path == name })
	return fmt.Sprintf("/config/%d/data", i), config[i].Data.Text()
}

// writtenLayers is what the overrides of a JSON or YAML config set, and the config without them. It answers where
// overridden refuses such a config for its rules alone, so that compare can say how those stand.
func writtenLayers(name, text string) (root *layer, overrides []layer, without string, ok bool) {
	if javascript(name) {
		return nil, nil, "", false
	}
	doc, ok := readDoc(text)
	list, listed := doc["overrides"].([]any)
	if !ok || !listed {
		return nil, nil, "", false
	}
	for _, one := range list {
		override, ok := one.(map[string]any)
		if !ok {
			return nil, nil, "", false
		}
		o := layer{Rules: map[string]json.RawMessage{}}
		for key, value := range override {
			switch key {
			case "files":
				switch files := value.(type) {
				case string:
					o.Files = []string{files}
				case []any:
					for _, f := range files {
						glob, ok := f.(string)
						if !ok {
							return nil, nil, "", false
						}
						o.Files = append(o.Files, glob)
					}
				}
			case "rules":
				rules, ok := value.(map[string]any)
				if !ok {
					return nil, nil, "", false
				}
				for rule, setting := range rules {
					// A print writes each setting as null or a list, and a config may leave the list out.
					if _, list := setting.([]any); !list && setting != nil {
						setting = []any{setting}
					}
					raw, err := json.Marshal(setting)
					if err != nil {
						return nil, nil, "", false
					}
					o.Rules[rule] = raw
				}
			case "customSyntax", "name", "plugins":
			default:
				return nil, nil, "", false
			}
		}
		if len(o.Files) == 0 {
			return nil, nil, "", false
		}
		overrides = append(overrides, o)
	}
	// The print holds what the overrides set for its probe, so what the file itself says of every file goes before it.
	raw, err := json.Marshal(doc)
	if err != nil || json.Unmarshal(raw, &root) != nil {
		return nil, nil, "", false
	}
	for rule, setting := range root.Rules {
		root.Rules[rule] = listedSetting(setting)
	}
	delete(doc, "overrides")
	rest, err := json.Marshal(doc)
	if err != nil {
		return nil, nil, "", false
	}
	return root, overrides, string(rest), true
}

// listedSetting is a setting as a print writes it, null or a list; a config may leave the list out.
func listedSetting(setting json.RawMessage) json.RawMessage {
	if text := strings.TrimSpace(string(setting)); text == "null" || strings.HasPrefix(text, "[") {
		return setting
	}
	return json.RawMessage("[" + string(setting) + "]")
}

// extends says whether a JSON or YAML config takes from another.
func extends(text string) bool {
	doc, ok := readDoc(text)
	return ok && doc["extends"] != nil
}
