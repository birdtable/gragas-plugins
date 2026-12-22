package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// typedRulesFile is made by _pnpm/typed_rules.mjs from the installed typescript-eslint at the version installs.yaml
// holds; the pnpm test compares the two.
//
//go:embed typed_rules.json
var typedRulesFile []byte

// typedGlob is the files a rule that needs types lints: ESLint has type information for TypeScript alone here, and
// stops on a JavaScript file that such a rule reaches.
const typedGlob = "**/*.{ts,mts,cts,tsx}"

// needsTypes says whether the rule of this key reads type information. A typescript-eslint rule the data file does not
// know counts as one that does.
func needsTypes(key string) (bool, error) {
	name, ok := strings.CutPrefix(key, scopeMark+"typescript-eslint/")
	if !ok {
		return false, nil
	}
	var doc struct {
		Rules map[string]bool `json:"rules"`
	}
	if err := json.Unmarshal(typedRulesFile, &doc); err != nil {
		return false, fmt.Errorf("typed_rules.json: %w", err)
	}
	typed, known := doc.Rules[name]
	return typed || !known, nil
}

// numberRules are the rules whose first option may be a bare number, so that a number in value cannot be told from the
// severity's own.
var numberRules = []string{
	"complexity", "indent", "indent-legacy", "max-classes-per-file", "max-depth", "max-len", "max-lines",
	"max-lines-per-function", "max-nested-callbacks", "max-params", "max-statements",
}

// tsconfig is what a run of a typed preset finds in its scratch folder where the project's config set holds none.
const tsconfig = `{"compilerOptions":{"strict":true,"noEmit":true},"include":["**/*.ts","**/*.tsx","**/*.mts","**/*.cts"]}` + "\n"

// placedTsconfig is the tsconfig.json a lint run places: one, where a config of the set turns projectService on and
// the set holds no tsconfig.json of its own, since a placed file never goes over one that is there.
func placedTsconfig(config []wire.Config) []wire.File {
	if slices.ContainsFunc(config, func(f wire.Config) bool { return path.Base(f.Path) == "tsconfig.json" }) ||
		!slices.ContainsFunc(config, func(f wire.Config) bool {
			return f.Data != nil && strings.Contains(string(f.Data.Data), "projectService")
		}) {
		return nil
	}
	return []wire.File{{Path: "tsconfig.json", Data: wire.Bytes{Data: []byte(tsconfig)}}}
}
