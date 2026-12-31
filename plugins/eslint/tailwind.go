package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rules of better-tailwindcss read the project's stylesheet from the folder ESLint runs in, and take Tailwind's own
// theme where they find none. The built file writes each path of their options from the repository's root, and throws
// where the stylesheet is not there.
const (
	tailwindPrefix   = "better-tailwindcss/"
	stylesheetKey    = "entryPoint"
	stylesheetImport = "import { existsSync } from \"node:fs\";\n"
	stylesheetCheck  = "const stylesheet = (path) => {\n  if (!existsSync(path)) {\n" +
		"    throw new Error(\"better-tailwindcss: the stylesheet \" + path + \" is not there\");\n  }\n  return path;\n};\n"
	stylesheetMark = "gragas:stylesheet/"
)

// pathOptions are the options of those rules that name a path.
var pathOptions = []string{stylesheetKey, "cwd", "tsconfig"}

// refuseNoStylesheet refuses a rule that is on and names no stylesheet: with none it judges by Tailwind's default
// theme, which is not the project's.
func refuseNoStylesheet(i int, e wire.PresetEntry) error {
	if e.Off || !strings.HasPrefix(e.Key, tailwindPrefix) {
		return nil
	}
	var options map[string]json.RawMessage
	var stylesheet string
	if json.Unmarshal(e.Options, &options) != nil || json.Unmarshal(options[stylesheetKey], &stylesheet) != nil || stylesheet == "" {
		return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s names no %s: without the project's stylesheet it judges by Tailwind's default theme", e.Key, stylesheetKey)
	}
	return nil
}

// fromRoot is the rule's value with a mark before each path that is not absolute, which shown writes as JavaScript.
func fromRoot(value json.RawMessage) (json.RawMessage, error) {
	var parts []json.RawMessage
	var options map[string]json.RawMessage
	if json.Unmarshal(value, &parts) != nil || len(parts) < 2 || json.Unmarshal(parts[1], &options) != nil {
		return value, nil
	}
	for key, raw := range options {
		var path string
		if !slices.Contains(pathOptions, key) || json.Unmarshal(raw, &path) != nil || strings.HasPrefix(path, "/") {
			continue
		}
		marked := rootMark + "/" + path
		if key == stylesheetKey {
			marked = stylesheetMark + path
		}
		written, err := marshal(marked)
		if err != nil {
			return nil, plugin.Bugf("preset: %v", err)
		}
		options[key] = written
	}
	var err error
	if parts[1], err = marshal(options); err != nil {
		return nil, plugin.Bugf("preset: %v", err)
	}
	return marshal(parts)
}
