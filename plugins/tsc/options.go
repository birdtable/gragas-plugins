package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// optionsList is the compiler options the pinned TypeScript accepts in a tsconfig: the names in its
// optionDeclarations that are not limited to the command line, each with its kind (boolean, string, number, enum, list
// or object), under a first line naming the version.
//
//go:embed options.txt
var optionsList string

// pinned is the TypeScript version the list is read from, known the names on it, and kinds the kind of each.
var pinned, known, kinds = readOptions(optionsList)

func readOptions(list string) (string, map[string]bool, map[string]string) {
	head, lines, _ := strings.Cut(list, "\n")
	version, _, _ := strings.Cut(strings.TrimPrefix(head, "# version "), ",")
	set, kind := map[string]bool{}, map[string]string{}
	for line := range strings.Lines(lines) {
		name, k, _ := strings.Cut(strings.TrimSpace(line), " ")
		set[name], kind[name] = true, k
	}
	return version, set, kind
}

// gone are the options of the list that the compiler of 7 refuses in a tsconfig, whatever the value (recorded at
// 7.0.2: TS5023 and TS5102).
var gone = []string{"baseUrl", "charset", "downlevelIteration", "importsNotUsedAsValues", "keyofStringsOnly",
	"noImplicitUseStrict", "noStrictGenericChecks", "out", "outFile", "preserveValueImports",
	"suppressExcessPropertyErrors", "suppressImplicitAnyIndexErrors"}

// goneValues are the values of an option that the compiler of 7 refuses, in lower case (recorded at 7.0.2: TS5095,
// TS5108 and TS6046).
var goneValues = map[string][]string{
	"allowSyntheticDefaultImports": {"false"},
	"alwaysStrict":                 {"false"},
	"esModuleInterop":              {"false"},
	"module":                       {"amd", "none", "system", "umd"},
	"moduleResolution":             {"classic", "node", "node10"},
	"target":                       {"es3", "es5"},
}

// refuseUnknownOptions refuses an entry whose key is no compiler option of the pinned TypeScript, and an entry
// that carries options of its own: a compiler option is its value, and the preset has no place for anything more,
// so both would otherwise be written for tsc to fail on, or left out without a word. Options that are not an object
// are left to the preset writer, which refuses them.
func refuseUnknownOptions(version string, entries []wire.PresetEntry) error {
	for i, e := range entries {
		if native(version) && slices.Contains(gone, e.Key) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "TypeScript %s has no compiler option %q: TypeScript 7 removed it", version, e.Key)
		}
		if value := strings.ToLower(strings.Trim(string(e.Value), `"`)); native(version) && slices.Contains(goneValues[e.Key], value) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/value", i), "TypeScript %s does not take %q for the compiler option %q: TypeScript 7 removed that value", version, value, e.Key)
		}
		if !known[e.Key] {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "TypeScript %s has no compiler option %q that a tsconfig can set: it is misspelled, limited to the command line, or added by a newer TypeScript than this plugin knows", pinned, e.Key)
		}
		if hides(hiding, e.Key, e.Value) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "the compiler option %q makes a run leave findings out or write files", e.Key)
		}
		var options map[string]json.RawMessage
		if json.Unmarshal(e.Options, &options) != nil {
			continue
		}
		if len(options) > 0 {
			name := slices.Min(slices.Collect(maps.Keys(options)))
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "the entry for %q has the option %q: a compiler option is its value alone, and tsc has no place for it", e.Key, name)
		}
	}
	return nil
}
