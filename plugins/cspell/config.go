package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// settings is what the plugin reads of the project's cspell config: the main file, which the run names, and its
// keys with those of the files it imports. main is "" when there is no config.
type settings struct {
	main string
	keys map[string]any
	// dictionaries are the imported dictionary packages' settings files, each once, in the order imported.
	dictionaries []string
	// lists is the words the built file lists for some files alone.
	lists []listed
	// names is every config path, which no fixture may take.
	names []string
	// unlisted is whether the config imports the built file and it was not given, so a run reads it first.
	unlisted bool
}

// optionKeys are the settings of the spelling check an entry carries as its options, and the preset writes.
var optionKeys = []string{
	"allowCompoundWords", "caseSensitive", "dictionaries", "dictionaryDefinitions", "enableFiletypes",
	"enabledFileTypes", "enabledLanguageIds", "files", "flagWords", "globRoot", "ignorePaths", "ignoreRandomStrings",
	"ignoreRegExpList", "ignoreWords", "includeRegExpList", "languageId", "loadDefaultConfiguration",
	"maxDuplicateProblems", "maxFileSize", "maxNumberOfProblems", "minRandomLength", "minWordLength",
	"noSuggestDictionaries", "patterns", "softWordBreakDefinitions", "softWordBreaks", "substitutionDefinitions",
	"substitutions", "unknownWords", "useIntlWordSegmentation", "userWords", "vfs", "words",
}

// The plugin reads a config by an allowlist of the keys of cspell 10.4.0. A key is carried in the entry (language as
// its value, enabled as whether it is on, optionKeys as its options), is "import", or is one of neutralKeys, or is
// refused: refusedKeys say why, and a key in none of the lists, one a later cspell adds among them, is refused by
// name. A refused key that is null or false is not set.

// neutralKeys are the keys that cannot make the check pass a word it would report, and why each cannot.
var neutralKeys = map[string]string{
	"$schema":              "it is for editors",
	"cache":                "the run uses no cache",
	"description":          "it is a note",
	"enableGlobDot":        "the run names each file",
	"engines":              "it states versions",
	"gitignoreRoot":        "the run reads no .gitignore",
	"id":                   "it is a label",
	"name":                 "it is a label",
	"noConfigSearch":       "the run searches for no config",
	"numSuggestions":       "it only shapes suggestions",
	"readonly":             "it guards the config file",
	"showStatus":           "it only styles the output",
	"spellCheckDelayMs":    "it is for editors",
	"suggestWords":         "it only shapes suggestions",
	"suggestionNumChanges": "it only shapes suggestions",
	"suggestionsTimeout":   "it only shapes suggestions",
	"useGitignore":         "the run reads no .gitignore",
	"validateDirectives":   "it can only report more",
	"version":              "it states the config's format",
}

// refusedKeys are the keys the plugin does not serve, and why.
var refusedKeys = map[string]string{
	"failFast":         "it stops at the first file with a finding, so the run would not report the rest",
	"features":         "it switches parts of cspell that the plugin does not know",
	"languageSettings": "it changes the settings by file type, and the plugin reads one setting for every file",
	"overrides":        "it changes the settings file by file, and the plugin reads one setting for every file",
	"pnpFiles":         "it names files that are loaded as code",
	"reporters":        "a reporter is code, and it replaces the JSON report the plugin reads",
	"usePnP":           "it loads a .pnp.cjs file, which is code",
}

// namesURL is whether anything in v names a web address, which cspell would fetch.
func namesURL(v any) bool {
	switch v := v.(type) {
	case string:
		s := strings.ToLower(strings.TrimSpace(v))
		return strings.HasPrefix(s, "http:") || strings.HasPrefix(s, "https:")
	case []any:
		return slices.ContainsFunc(v, namesURL)
	case map[string]any:
		for _, x := range v {
			if namesURL(x) {
				return true
			}
		}
	}
	return false
}

// parsed is one config file: its keys and the project files it imports.
type parsed struct {
	path         string
	keys         map[string]any
	imports      []string
	dictionaries []string
	lists        []listed
	// own is the reporter build wrote, which is no config.
	own bool
}

// readConfig reads the request's config: none, or one data file and the project files it imports, one level deep.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{keys: map[string]any{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	read := make([]parsed, len(config))
	var configs int
	for i, c := range config {
		if ownReporter(c) {
			read[i] = parsed{path: path.Clean(c.Path), own: true}
			continue
		}
		configs++
		p, err := parseConfig(c, i)
		if err != nil {
			return s, err
		}
		read[i] = p
		s.names = append(s.names, p.path)
	}
	if configs == 0 {
		return s, nil
	}
	imported := map[string]bool{}
	for _, p := range read {
		for _, name := range p.imports {
			imported[name] = true
		}
	}
	var mains []int
	for i, p := range read {
		if !p.own && !imported[p.path] {
			mains = append(mains, i)
		}
	}
	if len(mains) != 1 {
		return s, plugin.Refusedf("/config", "the plugin reads one config and the files it imports, and %d files are imported by no other", len(mains))
	}
	m := read[mains[0]]
	s.main = m.path
	at := fmt.Sprintf("/config/%d/data", mains[0])
	for _, name := range m.imports {
		i := slices.IndexFunc(read, func(p parsed) bool { return p.path == name })
		if i < 0 && name == builtPath {
			s.unlisted = true
			continue
		}
		if i < 0 {
			return s, plugin.Refusedf(at, "import names %q, and the project's config set does not hold that file, so its settings would not be read", name)
		}
		if len(read[i].imports) > 0 {
			return s, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%s is imported and itself imports another file: the plugin reads one level", name)
		}
		merge(s.keys, read[i].keys)
		s.lists = append(s.lists, read[i].lists...)
		s.addDictionaries(read[i].dictionaries)
	}
	for _, p := range read {
		if !p.own && p.path != m.path && !slices.Contains(m.imports, p.path) {
			return s, plugin.Refusedf("/config", "%s is not imported by %s, so cspell would not read it", p.path, m.path)
		}
	}
	merge(s.keys, m.keys)
	s.lists = append(s.lists, m.lists...)
	s.addDictionaries(m.dictionaries)
	return s, nil
}

func (s *settings) addDictionaries(names []string) {
	for _, n := range names {
		if !slices.Contains(s.dictionaries, n) {
			s.dictionaries = append(s.dictionaries, n)
		}
	}
}

// dictionaryPackage is whether an import names a published dictionary's settings file.
func dictionaryPackage(name string) bool {
	return strings.HasPrefix(name, "@cspell/dict-") && strings.HasSuffix(name, "/cspell-ext.json") && !strings.Contains(name, "..")
}

// merge lays from over into, as cspell lays a file over what it imports: lists are joined and other values replaced.
func merge(into, from map[string]any) {
	for k, v := range from {
		list, isList := v.([]any)
		held, heldList := into[k].([]any)
		if isList && heldList {
			into[k] = append(slices.Clone(held), list...)
			continue
		}
		into[k] = v
	}
}

// ownReporter is whether c is the reporter as build writes it: at its path, as build names it or as it lies in a
// project, and its bytes below the mark line. A proof hands it back among the built files.
func ownReporter(c wire.Config) bool {
	if p := path.Clean(c.Path); c.Data == nil || p != reporterName && p != besideBuilt {
		return false
	}
	mark, rest, found := strings.Cut(c.Data.Text(), "\n")
	// A line break JavaScript knows and Go does not would end the comment, and what follows it would run.
	return found && strings.HasPrefix(mark, "// ") && !strings.ContainsAny(mark, "\r\u2028\u2029") && rest == string(reporter)
}

// parseConfig reads one config file by its name.
func parseConfig(c wire.Config, i int) (parsed, error) {
	at := fmt.Sprintf("/config/%d/path", i)
	p := parsed{path: path.Clean(c.Path)}
	base := strings.ToLower(path.Base(p.path))
	ext := path.Ext(base)
	switch {
	case ext == ".js" || ext == ".cjs" || ext == ".mjs" || ext == ".ts":
		return p, plugin.Refusedf(at, "%s is a JavaScript config: the plugin reads data configs (.json, .jsonc, .yaml) and runs no code", c.Path)
	case strings.Contains(base, "cspell") && (ext == ".json" || ext == ".jsonc" || ext == ".yaml" || ext == ".yml"):
	default:
		return p, plugin.Refusedf(at, "%s is not a cspell config name, which holds cspell and ends in .json, .jsonc, .yaml or .yml", c.Path)
	}
	data := fmt.Sprintf("/config/%d/data", i)
	if c.Data == nil {
		return p, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB): put long word lists in a dictionary file", c.Path)
	}
	read := parseJSONC
	if ext == ".yaml" || ext == ".yml" {
		read = parseYAML
	}
	keys, err := read(c.Data.Text())
	if err != nil {
		return p, plugin.Refusedf(data, "the config does not parse as a mapping: %v", err)
	}
	p.keys = keys
	// gragas reads a release's own built file by its name alone.
	if v, set := keys["overrides"]; set && (p.path == builtPath || p.path == presetName) {
		lists, ok := listedIn(v)
		if !ok || keys["globRoot"] != listedRoot || !same(keys["reporters"], reportersOf(lists)) {
			return p, plugin.Refusedf(data, "the built file's overrides are not the ones build writes: build it again")
		}
		p.lists = lists
		delete(keys, "overrides")
		delete(keys, "globRoot")
		delete(keys, "reporters")
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if why, refused := refusedKeys[k]; refused {
			if v := keys[k]; v != nil && v != false {
				return p, plugin.Refusedf(data, "%s is set, and %s", k, why)
			}
			continue
		}
		if _, neutral := neutralKeys[k]; !neutral && k != entryKey && k != "enabled" && k != "import" && !slices.Contains(optionKeys, k) {
			return p, plugin.Refusedf(data, "%s is no key the plugin knows, so it cannot tell what it does to the check", k)
		}
	}
	if namesURL(keys["dictionaryDefinitions"]) || namesURL(keys["vfs"]) {
		return p, plugin.Refusedf(data, "a dictionary names a web address, and the run reaches no network")
	}
	var imports []any
	switch v := keys["import"].(type) {
	case nil:
	case string:
		imports = []any{v}
	case []any:
		imports = v
	default:
		return p, plugin.Refusedf(data, "import is neither text nor a list")
	}
	delete(keys, "import")
	for _, v := range imports {
		name, ok := v.(string)
		if !ok {
			return p, plugin.Refusedf(data, "import holds something that is not text")
		}
		// A published dictionary's settings file is not the project's to read: the entry shows its name.
		if dictionaryPackage(name) {
			p.dictionaries = append(p.dictionaries, name)
			continue
		}
		name = strings.ReplaceAll(name, `\`, "/")
		if e := strings.ToLower(path.Ext(name)); e == ".js" || e == ".cjs" || e == ".mjs" || e == ".ts" {
			return p, plugin.Refusedf(data, "import names %q, a JavaScript file: the plugin runs no code", name)
		}
		joined := path.Join(path.Dir(p.path), name)
		if !strings.HasPrefix(name, "./") && !strings.HasPrefix(name, "../") || joined == ".." || strings.HasPrefix(joined, "../") {
			return p, plugin.Refusedf(data, "import names %q: the plugin follows a relative path inside the project, and a published @cspell/dict- package", name)
		}
		p.imports = append(p.imports, joined)
	}
	return p, nil
}

func parseJSONC(text string) (map[string]any, error) {
	d := json.NewDecoder(strings.NewReader(plainJSON(text)))
	d.UseNumber()
	var out map[string]any
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the document")
	}
	if out == nil {
		return nil, errors.New("the document is null")
	}
	return out, nil
}

func parseYAML(text string) (map[string]any, error) {
	d := yaml.NewDecoder(strings.NewReader(text))
	out := map[string]any{}
	if err := d.Decode(&out); errors.Is(err, io.EOF) {
		return map[string]any{}, nil
	} else if err != nil {
		return nil, err
	}
	var next any
	if err := d.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one document")
	}
	return out, nil
}

// plainJSON is text with its comments and its trailing commas taken out, strings left as they are.
func plainJSON(text string) string {
	var out bytes.Buffer
	comma := -1 // where a comma waits that nothing but space and comments has followed
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(text) && text[j] != '"' {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(text))
			out.WriteString(text[i:j])
			i, comma = j-1, -1
			continue
		case strings.HasPrefix(text[i:], "//"):
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return out.String() + "/*"
			}
			// The line breaks stay, so that a place in the plain text is on its line in the config.
			out.WriteByte(' ')
			out.WriteString(strings.Repeat("\n", strings.Count(text[i:i+end+4], "\n")))
			i += end + 3
			continue
		case c == ',':
			comma = out.Len()
		case c == '}' || c == ']':
			if comma >= 0 {
				out.Bytes()[comma] = ' '
			}
			comma = -1
		case c != ' ' && c != '\t' && c != '\r' && c != '\n':
			comma = -1
		}
		out.WriteByte(c)
	}
	return out.String()
}
