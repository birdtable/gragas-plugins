package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// flatFiles is the `files` of every config object the preset writes: the sources ESLint lints. An object without
// `files` would apply to every file ESLint meets, so each carries it.
const flatFiles = "**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"

// parsers are the config objects that let ESLint read the files the preset names: typescript-eslint's parser for every
// one of them, as typescript-eslint's own base config sets it (its rules ask for the parser's services, and die on a
// JavaScript file read by another parser), and JSX syntax for jsx and tsx. The parser is of the package the registry holds, which the install line
// names with typescript.
var parsers = []string{
	"  {\n    \"files\": [\n      \"" + flatFiles + "\"\n    ],\n    \"languageOptions\": {\n      \"parser\": tseslint.parser\n    }\n  }",
	"  {\n    \"files\": [\n      \"**/*.{jsx,tsx}\"\n    ],\n    \"languageOptions\": {\n      \"parserOptions\": {\n        \"ecmaFeatures\": {\n          \"jsx\": true\n        }\n      }\n    }\n  }",
}

// registered is a rule plugin the preset can register: the key prefix its rules carry, the package the project
// imports it from, and the expression that is the plugin object. Each package has a row in plugins/installs.yaml,
// and the manifest's install line names it at that row's version. A rule of a plugin that is not here is refused,
// so the preset never writes a registration for a package no install covers.
type registered struct {
	ident string // the name the import binds
	pkg   string // the package the import reads, resolved from the project that holds the config
	ref   string // the plugin object: what `plugins` maps the prefix to
}

// The scope mark is made at run time, not written in the key: the compiler packs the program's string literals
// side by side in the wasm, and a literal that starts with it would sit against the text before it and read as an
// email address to the public-text scan of the committed binary.
var scopeMark = string([]byte{64})

// Each package's default export is the plugin object (it holds `rules`), checked by importing every package at its
// installs.yaml version under eslint 10.16.0; typescript-eslint's is its `plugin` member.
var registry = map[string]registered{
	scopeMark + "typescript-eslint":                {ident: "tseslint", pkg: "typescript-eslint", ref: "tseslint.plugin"},
	scopeMark + "eslint-community/eslint-comments": {ident: "eslintComments", pkg: scopeMark + "eslint-community/eslint-plugin-eslint-comments", ref: "eslintComments"},
	scopeMark + "tanstack/query":                   {ident: "tanstackQuery", pkg: scopeMark + "tanstack/eslint-plugin-query", ref: "tanstackQuery"},
	scopeMark + "eslint-react":                     {ident: "eslintReact", pkg: scopeMark + "eslint-react/eslint-plugin", ref: "eslintReact"},
	"better-tailwindcss":                           {ident: "betterTailwind", pkg: "eslint-plugin-better-tailwindcss", ref: "betterTailwind"},
	"import-x":                                     {ident: "importX", pkg: "eslint-plugin-import-x", ref: "importX"},
	"jsx-a11y-x":                                   {ident: "jsxA11yX", pkg: "eslint-plugin-jsx-a11y-x", ref: "jsxA11yX"},
	"react":                                        {ident: "react", pkg: "eslint-plugin-react", ref: "react"},
	"react-hooks":                                  {ident: "reactHooks", pkg: "eslint-plugin-react-hooks", ref: "reactHooks"},
	"react-you-might-not-need-an-effect":           {ident: "reactEffect", pkg: "eslint-plugin-react-you-might-not-need-an-effect", ref: "reactEffect"},
	"zod":                                          {ident: "zod", pkg: "eslint-plugin-zod", ref: "zod"},
	"vitest":                                       {ident: "vitest", pkg: scopeMark + "vitest/eslint-plugin", ref: "vitest"},
	"check-file":                                   {ident: "checkFile", pkg: "eslint-plugin-check-file", ref: "checkFile"},
	"i18next":                                      {ident: "i18next", pkg: "eslint-plugin-i18next", ref: "i18next"},
	"react-refresh":                                {ident: "reactRefresh", pkg: "eslint-plugin-react-refresh", ref: "reactRefresh"},
	"storybook":                                    {ident: "storybook", pkg: "eslint-plugin-storybook", ref: "storybook"},
}

// written is the config of the entries in parts, with every object held in at. The SDK's declarative writer decides
// every rule's severity and options, and this reshapes its object: the rules of core ESLint in one config object, and
// the rules of each plugin in an object that registers the plugin under its prefix. Every object carries `files`. The
// import of each plugin sits in the file, so under an isolated linker the package resolves from the project's own
// node_modules. A refusal points at /entries/<n> of the entries given.
func (e Eslint) written(version, mark string, entries []wire.PresetEntry, at scope) ([]flatConfig, []wire.NotDone, error) {
	if err := refuseNoPlace(entries); err != nil {
		return nil, nil, err
	}
	entries, unlinted, err := untypedIn(entries, at)
	if err != nil {
		return nil, nil, plugin.Bugf("preset: %v", err)
	}
	bans, err := readBans(entries)
	if err != nil {
		return nil, nil, err
	}
	merged, _, err := writeBans(bans)
	if err != nil {
		return nil, nil, err
	}
	// the declarative writer is given neither the bans, which are merged here, nor a list, which it would write as one
	// option. from is where each entry it is given stands in entries.
	declared := []wire.BuildEntry{}
	var from []int
	for i, entry := range entries {
		if _, _, ok := splitBan(entry.Key); ok {
			continue
		}
		if _, _, ok := listOf(entry); ok {
			entry.Value, entry.Options = nil, nil
		}
		declared = append(declared, wire.BuildEntry{PresetEntry: entry, Files: []string{}, Exempt: []string{}})
		from = append(from, i)
	}
	resp, err := e.Plugin.Build(wire.BuildRequest{ToolVersion: version, VersionFrom: wire.VersionManifest, Mark: mark,
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: declared}}})
	if err != nil {
		return nil, nil, repointed(err, "/packages/0/entries/", "/entries/", from)
	}
	var parts []flatConfig
	for _, f := range resp.Files {
		p, err := reshapeParts(f.Text, entries, merged, at)
		if err != nil {
			return nil, nil, err
		}
		parts = append(parts, p)
	}
	return parts, append(resp.NotDone, unlinted...), nil
}

// repointed is err with a pointer that starts with old made to start with new, its entry's number taken through from.
func repointed(err error, old, new string, from []int) error {
	var refused *wire.Error
	if !errors.As(err, &refused) {
		return err
	}
	rest, ok := strings.CutPrefix(refused.Path, old)
	if !ok {
		return err
	}
	number, tail, _ := strings.Cut(rest, "/")
	n, numbered := strconv.Atoi(number)
	if numbered != nil || n < 0 || n >= len(from) {
		return err
	}
	out := *refused
	out.Path = new + strconv.Itoa(from[n])
	if tail != "" {
		out.Path += "/" + tail
	}
	return &out
}

// projectService is the member of the typed rules' object that has them read the project's tsconfig.
const projectService = "    \"languageOptions\": {\n      \"parserOptions\": {\n        \"projectService\": true\n      }\n    },\n"

// tsconfigNote stands at the head of a built config that has a typed rule.
const tsconfigNote = "typed rules need a tsconfig.json that holds the linted files"

// filesOf is the files a rule of this key stands on, in an object held in at.
func filesOf(key string, at scope) ([]string, error) {
	if key == addonsRule {
		// the main file is named from the config's folder, and below a folder it is any .storybook/main
		if len(at.within) > 0 {
			return []string{"**/" + mainFiles}, nil
		}
		return []string{mainFiles}, nil
	}
	if strings.HasPrefix(key, storyPrefix) {
		return storyFiles, nil
	}
	needs, err := needsTypes(key)
	if err != nil {
		return nil, plugin.Bugf("preset: %v", err)
	}
	if needs || typeScriptAlone(key) {
		return []string{typedGlob}, nil
	}
	return at.linted(), nil
}

// scope is where a config object holds: every alternative of within is a list of globs a file matches all of, and
// exempt is the globs it is not held in. The zero scope is the preset's: every file the object names.
type scope struct {
	within [][]string
	exempt []string
}

// head is the object's `files`, and its `ignores` where the scope has any.
func (s scope) head(files []string) string {
	var items []string
	for _, f := range files {
		if len(s.within) == 0 {
			items = append(items, quote(f))
		}
		for _, all := range s.within {
			var and []string
			for _, glob := range append(slices.Clone(all), f) {
				and = append(and, quote(glob))
			}
			items = append(items, "["+strings.Join(and, ", ")+"]")
		}
	}
	out := "    \"files\": [\n      " + strings.Join(items, ",\n      ") + "\n    ],\n"
	if len(s.exempt) > 0 {
		var not []string
		for _, glob := range s.exempt {
			not = append(not, quote(glob))
		}
		out += "    \"ignores\": [\n      " + strings.Join(not, ",\n      ") + "\n    ],\n"
	}
	return out
}

// flatConfig is a config file in parts: its comment lines, its imports, and its objects.
type flatConfig struct {
	head    string
	imports []string
	objects []string
	plugins map[string]loaded // the plugins of packages its objects register, by prefix
}

// loaded is a plugin a config registers: the line that imports it, and the expression that is the plugin object.
type loaded struct {
	line, ref string
}

func (c flatConfig) assemble() string {
	var out strings.Builder
	out.WriteString(c.head)
	if len(c.imports) > 0 {
		out.WriteString("\n")
		for _, i := range c.imports {
			out.WriteString(i)
		}
		out.WriteString("\n")
	}
	// once for the file: ESLint refuses two objects under one plugin name
	if slices.ContainsFunc(c.objects, func(o string) bool { return strings.Contains(o, trialMember) }) {
		out.WriteString(trialPlugin() + "\n")
	}
	if len(c.objects) == 0 {
		out.WriteString("export default [];\n")
	} else {
		out.WriteString("export default [\n" + strings.Join(c.objects, ",\n") + "\n];\n")
	}
	return out.String()
}

// reshape is the whole file as the preset writes it.
func reshape(text string, entries []wire.PresetEntry, merged map[string]json.RawMessage) (string, error) {
	parts, err := reshapeParts(text, entries, merged, scope{})
	if err != nil {
		return "", err
	}
	return parts.assemble(), nil
}

// reshapeParts reads the declarative writer's file, `export default { "rules": {...} };` under its comment lines, and
// writes the flat config from it, with the merged bans and each list in place.
func reshapeParts(text string, entries []wire.PresetEntry, merged map[string]json.RawMessage, at scope) (flatConfig, error) {
	head, body, ok := strings.Cut(text, "export default ")
	if !ok {
		return flatConfig{}, plugin.Bugf("preset: the declarative preset has no default export to reshape")
	}
	var doc struct {
		Rules map[string]json.RawMessage `json:"rules"`
	}
	dec := json.NewDecoder(strings.NewReader(strings.TrimSuffix(strings.TrimSpace(body), ";")))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return flatConfig{}, plugin.Bugf("preset: the declarative preset is not the object this plugin reshapes: %v", err)
	}
	if doc.Rules == nil {
		doc.Rules = map[string]json.RawMessage{}
	}
	for _, entry := range entries {
		if list, _, ok := listOf(entry); ok && doc.Rules[entry.Key] != nil {
			written, err := appendList(doc.Rules[entry.Key], list)
			if err != nil {
				return flatConfig{}, err
			}
			doc.Rules[entry.Key] = written
		}
	}
	maps.Copy(doc.Rules, merged)
	groups := map[string][]string{} // the prefix ("" for core ESLint) to its rule keys
	checkers := map[string]wire.Checker{}
	typed := map[string][]string{} // the same, of the rules that need types, which stand on TypeScript files alone
	alone := map[string][]string{} // the same, of the rules that stand on TypeScript files alone and need no types
	var settings []string
	if written, ok := doc.Rules[directivesKey]; ok {
		object, err := directivesObject(written, at)
		if err != nil {
			return flatConfig{}, err
		}
		settings = append(settings, object)
		delete(doc.Rules, directivesKey)
	}
	for key := range doc.Rules {
		prefix := ""
		if i := strings.LastIndex(key, "/"); i >= 0 {
			prefix = key[:i]
		}
		if _, ok := registry[prefix]; prefix != "" && !ok && (prefix != trialPrefix || merged[key] == nil) {
			at := slices.IndexFunc(entries, func(e wire.PresetEntry) bool { return e.Key == key })
			if at < 0 || entries[at].Checker == nil {
				return flatConfig{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/key", max(at, 0)), "the rule %q is of the plugin %q, which this plugin does not register: it has no row in plugins/installs.yaml, so the preset cannot import it, and its entry names no checker code", key, prefix)
			}
			checkers[prefix] = *entries[at].Checker
		}
		needs, err := needsTypes(key)
		if err != nil {
			return flatConfig{}, plugin.Bugf("preset: %v", err)
		}
		if needs {
			typed[prefix] = append(typed[prefix], key)
			continue
		}
		if typeScriptAlone(key) {
			alone[prefix] = append(alone[prefix], key)
			continue
		}
		groups[prefix] = append(groups[prefix], key)
	}
	prefixes := make([]string, 0, len(groups))
	for p := range groups {
		prefixes = append(prefixes, p)
	}
	slices.Sort(prefixes) // core ("") first, then each plugin by prefix

	var imports []string
	var objects []string
	plugins := map[string]loaded{}
	if len(settings)+len(prefixes)+len(alone)+len(typed) > 0 {
		ts := registry[scopeMark+"typescript-eslint"]
		imports = append(imports, "import "+ts.ident+" from "+quote(ts.pkg)+";\n")
		objects = slices.Clone(parsers)
		if some, _ := at.astro(); some {
			imports = append(imports, astroImport)
			objects = append(objects, astroObject)
		}
		objects = append(objects, settings...)
	}
	for _, key := range slices.Sorted(maps.Keys(doc.Rules)) {
		if !strings.HasPrefix(key, tailwindPrefix) {
			continue
		}
		written, err := fromRoot(doc.Rules[key])
		if err != nil {
			return flatConfig{}, err
		}
		doc.Rules[key] = written
		if strings.Contains(string(written), stylesheetMark) && !slices.Contains(imports, stylesheetCheck) {
			imports = append(imports, stylesheetImport, stylesheetCheck)
		}
	}
	if value, ok := doc.Rules[zonesRule]; ok {
		written, err := rooted(value)
		if err != nil {
			return flatConfig{}, err
		}
		doc.Rules[zonesRule] = written
		imports = append(imports, pathImport, resolverImport)
		objects = append(objects, "  {\n"+at.head(at.linted())+resolverSettings+"  }")
	}
	object := func(files []string, prefix, language string, keys []string) error {
		slices.Sort(keys)
		var o bytes.Buffer
		o.WriteString("  {\n" + at.head(files) + language)
		if prefix == trialPrefix {
			if !slices.Contains(imports, builtinImport) {
				imports = append(imports, builtinImport)
			}
			o.WriteString("    \"plugins\": {\n      " + trialMember + "\n    },\n")
		} else if prefix != "" {
			r := registry[prefix]
			line, ref := "import "+r.ident+" from "+quote(r.pkg)+";\n", r.ref
			if code, ok := checkers[prefix]; ok {
				line, ref = checkerImport(prefix, code)
			}
			if !slices.Contains(imports, line) {
				imports = append(imports, line)
			}
			plugins[prefix] = loaded{line: line, ref: ref}
			o.WriteString("    \"plugins\": {\n      " + quote(prefix) + ": " + ref + "\n    },\n")
		}
		o.WriteString("    \"rules\": {\n")
		for i, k := range keys {
			var v bytes.Buffer
			if err := json.Indent(&v, doc.Rules[k], "      ", "  "); err != nil {
				return plugin.Bugf("preset: the rule %q has no JSON value: %v", k, err)
			}
			o.WriteString("      " + quote(k) + ": " + shown(v.String()))
			if i < len(keys)-1 {
				o.WriteString(",")
			}
			o.WriteString("\n")
		}
		o.WriteString("    }\n  }")
		objects = append(objects, o.String())
		return nil
	}
	for _, p := range prefixes {
		if p == "storybook" {
			// Its rules stand on its own files.
			main := slices.DeleteFunc(slices.Clone(groups[p]), func(k string) bool { return k != addonsRule })
			story := slices.DeleteFunc(groups[p], func(k string) bool { return k == addonsRule })
			if len(story) > 0 {
				if err := object(storyFiles, p, "", story); err != nil {
					return flatConfig{}, err
				}
			}
			if len(main) > 0 {
				files, err := filesOf(addonsRule, at)
				if err != nil {
					return flatConfig{}, err
				}
				if err := object(files, p, "", main); err != nil {
					return flatConfig{}, err
				}
			}
			continue
		}
		if err := object(at.linted(), p, "", groups[p]); err != nil {
			return flatConfig{}, err
		}
	}
	for _, p := range slices.Sorted(maps.Keys(alone)) {
		if err := object([]string{typedGlob}, p, "", alone[p]); err != nil {
			return flatConfig{}, err
		}
	}
	for _, p := range slices.Sorted(maps.Keys(typed)) {
		if err := object([]string{typedGlob}, p, projectService, typed[p]); err != nil {
			return flatConfig{}, err
		}
	}
	return flatConfig{head: head, imports: imports, objects: objects, plugins: plugins}, nil
}

// quote is a JSON string, which is also a JS string.
func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
