package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	// names is every config path, which no fixture may take.
	names []string
}

// optionKeys are the settings of the spelling check an entry carries as its options, and the preset writes.
var optionKeys = []string{
	"allowCompoundWords", "caseSensitive", "dictionaries", "flagWords", "ignorePaths", "ignoreRegExpList",
	"ignoreWords", "minWordLength", "words",
}

// refusedKeys are the keys the plugin does not serve, and why.
var refusedKeys = [...]struct{ key, why string }{
	{"reporters", "a reporter is code, and it replaces the JSON report the plugin reads"},
	{"usePnP", "it loads a .pnp.cjs file, which is code"},
	{"pnpFiles", "it names files that are loaded as code"},
	{"overrides", "it changes the settings file by file, and the plugin reads one setting for every file"},
	{"languageSettings", "it changes the settings by file type, and the plugin reads one setting for every file"},
	{"failFast", "it stops at the first file with a finding, so the run would not report the rest"},
}

// parsed is one config file: its keys and the project files it imports.
type parsed struct {
	path    string
	keys    map[string]any
	imports []string
}

// readConfig reads the request's config: none, or one data file and the project files it imports, one level deep.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{keys: map[string]any{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	read := make([]parsed, len(config))
	for i, c := range config {
		p, err := parseConfig(c, i)
		if err != nil {
			return s, err
		}
		read[i] = p
		s.names = append(s.names, p.path)
	}
	if len(read) == 0 {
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
		if !imported[p.path] {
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
		if i < 0 {
			return s, plugin.Refusedf(at, "import names %q, and the project's config set does not hold that file, so its settings would not be read", name)
		}
		if len(read[i].imports) > 0 {
			return s, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%s is imported and itself imports another file: the plugin reads one level", name)
		}
		merge(s.keys, read[i].keys)
	}
	for _, p := range read {
		if p.path != m.path && !slices.Contains(m.imports, p.path) {
			return s, plugin.Refusedf("/config", "%s is not imported by %s, so cspell would not read it", p.path, m.path)
		}
	}
	merge(s.keys, m.keys)
	return s, nil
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
	for _, r := range refusedKeys {
		if v, set := keys[r.key]; set && v != nil && v != false {
			return p, plugin.Refusedf(data, "%s is set, and %s", r.key, r.why)
		}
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
		// A published dictionary's settings file only declares its dictionary.
		if strings.HasPrefix(name, "@cspell/dict-") && strings.HasSuffix(name, "/cspell-ext.json") && !strings.Contains(name, "..") {
			continue
		}
		name = strings.ReplaceAll(name, `\`, "/")
		if e := strings.ToLower(path.Ext(name)); e == ".js" || e == ".cjs" || e == ".mjs" || e == ".ts" {
			return p, plugin.Refusedf(data, "import names %q, a JavaScript file: the plugin runs no code", name)
		}
		joined := path.Join(path.Dir(p.path), name)
		if !(strings.HasPrefix(name, "./") || strings.HasPrefix(name, "../")) || joined == ".." || strings.HasPrefix(joined, "../") {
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
			i += end + 3
			out.WriteByte(' ')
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
