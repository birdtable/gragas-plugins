package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// typedRulesFile is made by _pnpm/typed_rules.mjs from the installed typescript-eslint at the version installs.yaml
// holds; the pnpm test compares the two.
//
//go:embed typed_rules.json
var typedRulesFile []byte

// typedRules is typedRulesFile read, once for a call: each typescript-eslint entry asks it, more than one time.
var typedRules = sync.OnceValues(func() (map[string]bool, error) {
	var doc struct {
		Rules map[string]bool `json:"rules"`
	}
	err := json.Unmarshal(typedRulesFile, &doc)
	return doc.Rules, err
})

// typedGlob is the files a rule that needs types lints: ESLint has type information for TypeScript alone here, and
// stops on a JavaScript file that such a rule reaches.
const typedGlob = "**/*.{ts,mts,cts,tsx}"

// typedElsewhere is the rules of other registered plugins that need types, at the version installs.yaml holds.
// @vitest/eslint-plugin 1.6.28 says it of the first (meta.docs.requiresTypeChecking). @tanstack/eslint-plugin-query
// 5.108.6 says nothing of the second, which asks the type checker and reports nothing where there is none. The rest are
// the rules @eslint-react 5.28.8 marks TSC (its disable-type-checked config names the same five), and last the rule of a
// rulebook's own checker code that reads types.
var typedElsewhere = []string{
	"vitest/unbound-method", scopeMark + "tanstack/query/no-void-query-fn",
	scopeMark + "eslint-react/no-implicit-children", scopeMark + "eslint-react/no-implicit-key",
	scopeMark + "eslint-react/no-implicit-ref", scopeMark + "eslint-react/no-leaked-conditional-rendering",
	scopeMark + "eslint-react/no-unused-props",
	"rulebook/parsed-signatures",
}

// typeScriptOnly is the typescript-eslint rules that need no types and still stand on TypeScript files alone, each with
// why: on a JavaScript file its finding could only be mended with TypeScript syntax, or it forbids what that file has
// to do. typescript-eslint's own docs turn the first on for TypeScript files alone.
var typeScriptOnly = map[string]string{
	"explicit-module-boundary-types": "it asks for type annotations, which a JavaScript file cannot hold",
	"no-require-imports":             "it forbids require(), which is how a .cjs file imports",
}

// typeScriptAlone says whether the rule of this key is one of typeScriptOnly.
func typeScriptAlone(key string) bool {
	name, ok := strings.CutPrefix(key, scopeMark+"typescript-eslint/")
	_, named := typeScriptOnly[name]
	return ok && named
}

// needsTypes says whether the rule of this key reads type information. A typescript-eslint rule the data file does not
// know counts as one that does.
func needsTypes(key string) (bool, error) {
	key, _, _ = splitBan(key) // a ban is of its rule
	if slices.Contains(typedElsewhere, key) {
		return true, nil
	}
	name, ok := strings.CutPrefix(key, scopeMark+"typescript-eslint/")
	if !ok {
		return false, nil
	}
	rules, err := typedRules()
	if err != nil {
		return false, fmt.Errorf("typed_rules.json: %w", err)
	}
	typed, known := rules[name]
	return typed || !known, nil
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
