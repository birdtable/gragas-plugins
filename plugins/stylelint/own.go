package main

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

// A findings run may be given the built file itself as its config. That file is plain data this plugin wrote, so
// Stylelint runs with it: a print of one .css file would hold none of its overrides.

// builtShape is the text written makes: the mark's line, then `export default` of one JSON object. JavaScript ends the
// mark's comment at each of its line ends, U+2028 and U+2029 among them.
var builtShape = regexp.MustCompile(`^// [^\r\n\x{2028}\x{2029}]*\nexport default (\{\n(?:.*\n)*\});\n$`)

// isBuilt reports whether the config is a built file, of the keys build writes and no other.
func isBuilt(name, text string) bool {
	m := builtShape.FindStringSubmatch(text)
	if path.Base(name) != builtName || m == nil {
		return false
	}
	var config map[string]any
	if json.Unmarshal([]byte(m[1]), &config) != nil || hasProto(config) || !only(config, "rules", "overrides", directives) {
		return false
	}
	overrides, ok := config["overrides"].([]any)
	if !ok && config["overrides"] != nil {
		return false
	}
	return !slices.ContainsFunc(overrides, func(one any) bool {
		override, ok := one.(map[string]any)
		return !ok || !only(override, "files", "rules", directives)
	})
}

func only(object map[string]any, keys ...string) bool {
	for key := range object {
		if !slices.Contains(keys, key) {
			return false
		}
	}
	return true
}

// namesBuilt reports whether a project's config extends a built file: of JSON or YAML by a text under `extends`, of
// JavaScript by the folder anywhere in it, since the code is not run.
func namesBuilt(name, text string) bool {
	if javascript(name) {
		return strings.Contains(text, presetsDir+"/")
	}
	doc, ok := readDoc(text)
	if !ok {
		return false
	}
	under, isList := doc["extends"].([]any)
	if !isList {
		under = []any{doc["extends"]}
	}
	return slices.ContainsFunc(under, func(one any) bool {
		target, ok := one.(string)
		return ok && strings.Contains(target, presetsDir+"/")
	})
}
