package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// presetOf is the text of the one file the plugin writes for the preset request at body.
func presetOf(t *testing.T, request []byte) string {
	t.Helper()
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer(t, request), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Ok.Files) != 1 {
		t.Fatalf("the preset is not one file: %s", answer(t, request))
	}
	return resp.Ok.Files[0].Text
}

func caseRequest(t *testing.T, name string) []byte {
	t.Helper()
	req, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", name, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	return req
}

// ruleLine is a rule's key where the preset writes it: six spaces in, as the first thing on its line.
var ruleLine = regexp.MustCompile(`(?m)^ {6}"([^"]+)": \[$`)

// flatFault says why a preset text is not the flat config this plugin writes, and "" when it is: a default export that
// is an array, each object of it with `files`, each rule of a plugin under an object that registers the plugin's
// prefix, and the import of each registered plugin's package in the file.
func flatFault(text string) string {
	if !strings.Contains(text, "\nexport default [") {
		return "the default export is not an array"
	}
	_, body, _ := strings.Cut(text, "\nexport default [")
	for _, obj := range strings.Split(body, "\n  },") {
		if !strings.Contains(obj, `"rules": {`) && !strings.Contains(obj, `"linterOptions": {`) {
			continue
		}
		// the one object of ESLint's own config files, which holds no other rule
		if strings.Contains(obj, configFiles+"\"\n    ],\n    \"rules\": {\n      "+quote(defaultExportRule)+": \"off\"\n    }") {
			continue
		}
		if !strings.Contains(obj, "\"files\": [\n      \""+flatFiles+"\"\n    ],\n") && !strings.Contains(obj, "\"files\": [\n      \""+typedGlob+"\"\n    ],\n") {
			return "a config object has no files"
		}
		for _, m := range ruleLine.FindAllStringSubmatch(obj, -1) {
			slash := strings.LastIndex(m[1], "/")
			if slash < 0 {
				continue
			}
			prefix := m[1][:slash]
			r, ok := registry[prefix]
			if !ok {
				return "the rule " + m[1] + " is of a plugin the preset does not register"
			}
			if !strings.Contains(obj, "\"plugins\": {\n      \""+prefix+"\": "+r.ref+"\n    },\n") {
				return "the rule " + m[1] + " is in an object that does not register " + prefix
			}
			if !strings.Contains(text, "\nimport "+r.ident+" from \""+r.pkg+"\";\n") {
				return "the file does not import " + r.pkg
			}
		}
	}
	return ""
}

// without is text with the last occurrence of part taken out, which is in a config object that holds rules.
func without(text, part string) string {
	i := strings.LastIndex(text, part)
	if i < 0 {
		return text
	}
	return text[:i] + text[i+len(part):]
}

// TestPresetIsAFlatConfig: the presets of cases 8 and 17 hold the shape, and each plant (the registration taken out,
// `files` taken out, the import taken out, the old bare object) is refused by the same check.
func TestPresetIsAFlatConfig(t *testing.T) {
	for _, c := range []string{"8-preset", "17-preset"} {
		if why := flatFault(presetOf(t, caseRequest(t, c))); why != "" {
			t.Fatalf("case %s: %s", c, why)
		}
	}
	good := presetOf(t, caseRequest(t, "17-preset"))
	if !strings.Contains(good, "\"plugins\": {") || !strings.Contains(good, "import tseslint from") {
		t.Fatalf("case 17 does not register the plugin of its rules:\n%s", good)
	}
	plants := map[string]string{
		"the registration taken out": regexp.MustCompile(`(?s)    "plugins": \{.*?\n    \},\n`).ReplaceAllString(good, ""),
		"files taken out":            without(good, "    \"files\": [\n      \""+flatFiles+"\"\n    ],\n"),
		"the import taken out":       strings.Replace(good, "import tseslint from \"typescript-eslint\";\n", "", 1),
		"the old bare object":        strings.Replace(strings.Replace(good, "export default [", "export default {", 1), "\n];\n", "\n};\n", 1),
	}
	for name, plant := range plants {
		if plant == good {
			t.Fatalf("plant %q changed nothing", name)
		}
		if flatFault(plant) == "" {
			t.Fatalf("the check passes the preset with %s:\n%s", name, plant)
		}
	}
}

// TestEveryRegisteredPluginHasAnInstallRow: each package the preset can import has a row in plugins/installs.yaml for
// this plugin, and the manifest's install line names it at that row's version, so what a preset imports is what init
// tells a project to install.
func TestEveryRegisteredPluginHasAnInstallRow(t *testing.T) {
	rows, err := os.ReadFile(filepath.Join("..", "installs.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var install []string
	wiring, _ := manifest(t)["wiring"].(map[string]any)
	words, _ := wiring["install"].([]any)
	for _, w := range words {
		install = append(install, w.(string))
	}
	for prefix, r := range registry {
		row := regexp.MustCompile(`(?m)^  - plugin: eslint\n    package: "?` + regexp.QuoteMeta(r.pkg) + `"?\n    version: (\S+)\n`).FindStringSubmatch(string(rows))
		if row == nil {
			t.Fatalf("%s: plugins/installs.yaml has no eslint row for %s", prefix, r.pkg)
		}
		if !slices.Contains(install, r.pkg+"@"+row[1]) {
			t.Fatalf("%s: plugin.json's install does not name %s@%s", prefix, r.pkg, row[1])
		}
	}
}

// TestThePresetSetsTheParsers: a preset with core rules alone parses TypeScript and JSX, so a .ts file and a .tsx file
// are linted and not refused as syntax: typescript-eslint's parser on every file the preset lints, as typescript-eslint's
// own base config does, since its rules ask for the parser's services on JavaScript files too, and ecmaFeatures.jsx on jsx
// and tsx.
func TestThePresetSetsTheParsers(t *testing.T) {
	text := presetOf(t, presetRequest(entry("no-var", "error", "")))
	for _, want := range []string{
		"\nimport tseslint from \"typescript-eslint\";\n",
		"  {\n    \"files\": [\n      \"**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}\"\n    ],\n    \"languageOptions\": {\n      \"parser\": tseslint.parser\n    }\n  }",
		"  {\n    \"files\": [\n      \"**/*.{jsx,tsx}\"\n    ],\n    \"languageOptions\": {\n      \"parserOptions\": {\n        \"ecmaFeatures\": {\n          \"jsx\": true\n        }\n      }\n    }\n  }",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the preset lacks %q:\n%s", want, text)
		}
	}
}

// TestThePresetRegistersESLintReact: a rule of @eslint-react is written with the package that holds it imported and
// registered under the prefix its keys carry.
func TestThePresetRegistersESLintReact(t *testing.T) {
	text := presetOf(t, presetRequest(entry("@eslint-react/no-missing-key", "error", "")))
	for _, want := range []string{
		"\nimport eslintReact from \"@eslint-react/eslint-plugin\";\n",
		"\"@eslint-react\": eslintReact",
		"\"@eslint-react/no-missing-key\"",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the preset lacks %q:\n%s", want, text)
		}
	}
}
